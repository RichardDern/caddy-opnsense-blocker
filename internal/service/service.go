package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"git.dern.ovh/infrastructure/caddy-opnsense-blocker/internal/caddylog"
	"git.dern.ovh/infrastructure/caddy-opnsense-blocker/internal/config"
	"git.dern.ovh/infrastructure/caddy-opnsense-blocker/internal/engine"
	"git.dern.ovh/infrastructure/caddy-opnsense-blocker/internal/model"
	"git.dern.ovh/infrastructure/caddy-opnsense-blocker/internal/opnsense"
	"git.dern.ovh/infrastructure/caddy-opnsense-blocker/internal/store"
)

type Service struct {
	cfg          *config.Config
	store        *store.Store
	evaluator    *engine.Evaluator
	blocker      opnsense.AliasClient
	investigator Investigator
	logger       *log.Logger

	investigationQueueMu sync.Mutex
	investigationQueued  map[string]struct{}
	investigationQueue   chan string

	subscribersMu    sync.Mutex
	subscribers      map[uint64]chan model.Event
	nextSubscriberID uint64
}

type Investigator interface {
	Investigate(ctx context.Context, ip string, userAgents []string) (model.IPInvestigation, error)
}

func New(cfg *config.Config, db *store.Store, blocker opnsense.AliasClient, investigator Investigator, logger *log.Logger) *Service {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	service := &Service{
		cfg:          cfg,
		store:        db,
		evaluator:    engine.NewEvaluator(),
		blocker:      blocker,
		investigator: investigator,
		logger:       logger,
		subscribers:  make(map[uint64]chan model.Event),
	}
	if investigator != nil && cfg.Investigation.BackgroundWorkers > 0 {
		queueSize := cfg.Investigation.BackgroundBatchSize
		if queueSize < 64 {
			queueSize = 64
		}
		service.investigationQueue = make(chan string, queueSize)
		service.investigationQueued = make(map[string]struct{}, queueSize)
	}
	return service
}

func (s *Service) SubscribeEvents(ctx context.Context) <-chan model.Event {
	updates := make(chan model.Event, 64)
	if ctx == nil {
		ctx = context.Background()
	}

	s.subscribersMu.Lock()
	subscriberID := s.nextSubscriberID
	s.nextSubscriberID++
	s.subscribers[subscriberID] = updates
	s.subscribersMu.Unlock()

	go func() {
		<-ctx.Done()
		s.subscribersMu.Lock()
		delete(s.subscribers, subscriberID)
		s.subscribersMu.Unlock()
	}()

	return updates
}

func (s *Service) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	if s.investigationQueue != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.runInvestigationScheduler(ctx)
		}()
		for workerIndex := 0; workerIndex < s.cfg.Investigation.BackgroundWorkers; workerIndex++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.runInvestigationWorker(ctx)
			}()
		}
	}
	for _, source := range s.cfg.Sources {
		source := source
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.runSource(ctx, source)
		}()
	}
	<-ctx.Done()
	wg.Wait()
	return nil
}

func (s *Service) GetOverview(ctx context.Context, since time.Time, limit int, options model.OverviewOptions) (model.Overview, error) {
	overview, err := s.store.GetOverview(ctx, since, limit, options)
	if err != nil {
		return model.Overview{}, err
	}
	if err := s.decorateOverviewTopIPs(ctx, &overview); err != nil {
		return model.Overview{}, err
	}
	return overview, nil
}

func (s *Service) ListEvents(ctx context.Context, since time.Time, limit int, options model.EventListOptions) ([]model.Event, error) {
	items, err := s.store.ListEvents(ctx, since, limit, options)
	if err != nil {
		return nil, err
	}
	if err := s.decorateEvents(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) CountEvents(ctx context.Context, since time.Time, options model.EventListOptions) (int64, error) {
	return s.store.CountEvents(ctx, since, options)
}

func (s *Service) ListSourceNames() []string {
	if s == nil || s.cfg == nil || len(s.cfg.Sources) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(s.cfg.Sources))
	items := make([]string, 0, len(s.cfg.Sources))
	for _, source := range s.cfg.Sources {
		name := strings.TrimSpace(source.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		items = append(items, name)
	}
	sort.Strings(items)
	return items
}

func (s *Service) ListIPs(ctx context.Context, limit int, state string) ([]model.IPState, error) {
	return s.store.ListIPStates(ctx, limit, state)
}

func (s *Service) ListRecentIPs(ctx context.Context, since time.Time, limit int) ([]model.RecentIPRow, error) {
	items, err := s.store.ListRecentIPRows(ctx, since, limit)
	if err != nil {
		return nil, err
	}
	investigations, err := s.store.GetInvestigationsForIPs(ctx, recentRowIPs(items))
	if err != nil {
		return nil, err
	}
	for index := range items {
		state := model.IPState{
			IP:             items[index].IP,
			State:          items[index].State,
			ManualOverride: items[index].ManualOverride,
		}
		if investigation, ok := investigations[items[index].IP]; ok {
			items[index].Bot = investigation.Bot
		} else {
			s.enqueueInvestigation(items[index].IP)
		}
		backend := s.resolveOPNsenseStatus(ctx, state)
		items[index].Actions = actionAvailability(state, backend)
	}
	return items, nil
}

func (s *Service) GetIPDetails(ctx context.Context, ip string) (model.IPDetails, error) {
	normalized, err := normalizeIP(ip)
	if err != nil {
		return model.IPDetails{}, err
	}
	details, err := s.store.GetIPDetails(ctx, normalized, 0, 100, 100)
	if err != nil {
		return model.IPDetails{}, err
	}
	return s.decorateDetails(ctx, details)
}

func (s *Service) InvestigateIP(ctx context.Context, ip string) (model.IPDetails, error) {
	normalized, err := normalizeIP(ip)
	if err != nil {
		return model.IPDetails{}, err
	}
	details, err := s.store.GetIPDetails(ctx, normalized, 0, 100, 100)
	if err != nil {
		return model.IPDetails{}, err
	}
	fresh, err := s.refreshInvestigation(ctx, normalized, true)
	if err != nil {
		return model.IPDetails{}, err
	}
	if fresh != nil {
		details.Investigation = fresh
	}
	return s.decorateDetails(ctx, details)
}

func (s *Service) ForceBlock(ctx context.Context, ip string, actor string, reason string) error {
	return s.applyManualOverride(ctx, ip, model.ManualOverrideForceBlock, model.IPStateBlocked, actor, defaultReason(reason, "manual block"), "block")
}

func (s *Service) ForceAllow(ctx context.Context, ip string, actor string, reason string) error {
	return s.applyManualOverride(ctx, ip, model.ManualOverrideForceAllow, model.IPStateAllowed, actor, defaultReason(reason, "manual allow"), "unblock")
}

func (s *Service) ClearOverride(ctx context.Context, ip string, actor string, reason string) error {
	normalized, err := normalizeIP(ip)
	if err != nil {
		return err
	}
	reason = defaultReason(reason, "manual override cleared")
	state, err := s.store.ClearManualOverride(ctx, normalized, reason)
	if err != nil {
		return err
	}
	return s.store.AddDecision(ctx, &model.DecisionRecord{
		EventID:    state.LastEventID,
		IP:         normalized,
		SourceName: state.LastSourceName,
		Kind:       "manual",
		Action:     model.DecisionActionNone,
		Reason:     reason,
		Actor:      defaultActor(actor),
		Enforced:   false,
		CreatedAt:  time.Now().UTC(),
	})
}

func (s *Service) runSource(ctx context.Context, source config.SourceConfig) {
	s.pollSource(ctx, source)
	ticker := time.NewTicker(source.PollInterval.Duration)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pollSource(ctx, source)
		}
	}
}

func (s *Service) pollSource(ctx context.Context, source config.SourceConfig) {
	lines, err := s.readNewLines(ctx, source)
	if err != nil {
		s.logger.Printf("source %s: %v", source.Name, err)
		return
	}
	if len(lines) == 0 {
		return
	}

	profile := s.cfg.Profiles[source.Profile]
	for _, line := range lines {
		record, err := caddylog.ParseLine(line)
		if err != nil {
			if errors.Is(err, caddylog.ErrEmptyLine) {
				continue
			}
			s.logger.Printf("source %s: parse line: %v", source.Name, err)
			continue
		}
		if record.Status < profile.MinStatus || record.Status > profile.MaxStatus {
			continue
		}
		if err := s.processRecord(ctx, source, profile, record); err != nil {
			s.logger.Printf("source %s: process record: %v", source.Name, err)
		}
	}
}

func (s *Service) processRecord(ctx context.Context, source config.SourceConfig, profile config.ProfileConfig, record model.AccessLogRecord) error {
	state, found, err := s.store.GetIPState(ctx, record.ClientIP)
	if err != nil {
		return err
	}
	override := model.ManualOverrideNone
	if found {
		override = state.ManualOverride
	}

	decision := s.evaluator.Evaluate(record, profile, override)
	if override != model.ManualOverrideForceAllow && s.cfg.Investigation.BlockOnSpamhaus {
		investigationCtx := ctx
		cancel := func() {}
		if s.cfg.Investigation.Timeout.Duration > 0 {
			investigationCtx, cancel = context.WithTimeout(ctx, s.cfg.Investigation.Timeout.Duration)
		}
		investigation, investigationErr := s.ensureInvestigation(investigationCtx, record.ClientIP, []string{record.UserAgent}, false)
		cancel()
		if investigationErr != nil {
			s.logger.Printf("spamhaus check %s: %v", record.ClientIP, investigationErr)
		} else if spamhausStatusFromInvestigation(investigation) == model.SpamhausStatusListed {
			decision = forceSpamhausBlock(decision)
		}
	}
	event := model.Event{
		SourceName:      source.Name,
		ProfileName:     source.Profile,
		OccurredAt:      record.OccurredAt,
		RemoteIP:        record.RemoteIP,
		ClientIP:        record.ClientIP,
		Host:            record.Host,
		Method:          record.Method,
		URI:             record.URI,
		Path:            record.Path,
		Status:          record.Status,
		UserAgent:       record.UserAgent,
		Decision:        decision.Action,
		DecisionReason:  decision.PrimaryReason(),
		DecisionReasons: append([]string(nil), decision.Reasons...),
		Enforced:        false,
		RawJSON:         record.RawJSON,
		CreatedAt:       time.Now().UTC(),
	}

	var backendAction *model.OPNsenseAction
	if decision.Action == model.DecisionActionBlock && s.blocker != nil {
		result, blockErr := s.blocker.AddIPIfMissing(ctx, record.ClientIP)
		backendAction = &model.OPNsenseAction{
			IP:        record.ClientIP,
			Action:    "block",
			CreatedAt: time.Now().UTC(),
		}
		if blockErr != nil {
			backendAction.Result = "error"
			backendAction.Message = blockErr.Error()
		} else {
			backendAction.Result = result
			backendAction.Message = decision.PrimaryReason()
			event.Enforced = true
		}
	}

	if err := s.store.RecordEvent(ctx, &event); err != nil {
		return err
	}
	if decision.Action != model.DecisionActionNone {
		if err := s.store.AddDecision(ctx, &model.DecisionRecord{
			EventID:    event.ID,
			IP:         record.ClientIP,
			SourceName: source.Name,
			Kind:       "automatic",
			Action:     decision.Action,
			Reason:     strings.Join(decision.Reasons, ", "),
			Actor:      "engine",
			Enforced:   event.Enforced,
			CreatedAt:  time.Now().UTC(),
		}); err != nil {
			return err
		}
	}
	if backendAction != nil {
		if err := s.store.AddBackendAction(ctx, backendAction); err != nil {
			return err
		}
	}
	liveItems := []model.Event{event}
	if err := s.decorateEvents(ctx, liveItems); err != nil {
		s.logger.Printf("decorate live event %d: %v", event.ID, err)
	}
	s.publishEvent(liveItems[0])
	s.enqueueInvestigation(record.ClientIP)
	return nil
}

func (s *Service) runInvestigationScheduler(ctx context.Context) {
	s.enqueueMissingInvestigations(ctx)
	ticker := time.NewTicker(s.cfg.Investigation.BackgroundPollInterval.Duration)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.enqueueMissingInvestigations(ctx)
		}
	}
}

func (s *Service) publishEvent(event model.Event) {
	s.subscribersMu.Lock()
	channels := make([]chan model.Event, 0, len(s.subscribers))
	for _, updates := range s.subscribers {
		channels = append(channels, updates)
	}
	s.subscribersMu.Unlock()

	for _, updates := range channels {
		select {
		case updates <- event:
		default:
		}
	}
}

func (s *Service) runInvestigationWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ip := <-s.investigationQueue:
			func() {
				defer s.markInvestigationDone(ip)
				workerCtx, cancel := context.WithTimeout(ctx, s.cfg.Investigation.Timeout.Duration)
				_, err := s.refreshInvestigation(workerCtx, ip, false)
				cancel()
				if err != nil && !errors.Is(err, context.Canceled) {
					s.logger.Printf("investigation %s: %v", ip, err)
				}
			}()
		}
	}
}

func (s *Service) enqueueMissingInvestigations(ctx context.Context) {
	if s.investigationQueue == nil {
		return
	}
	since := time.Time{}
	if s.cfg.Investigation.BackgroundLookback.Duration > 0 {
		since = time.Now().UTC().Add(-s.cfg.Investigation.BackgroundLookback.Duration)
	}
	items, err := s.store.ListIPsWithoutInvestigation(ctx, since, s.cfg.Investigation.BackgroundBatchSize)
	if err != nil {
		s.logger.Printf("list IPs without investigation: %v", err)
		return
	}
	for _, item := range items {
		s.enqueueInvestigation(item)
	}
}

func (s *Service) enqueueInvestigation(ip string) {
	if s.investigationQueue == nil {
		return
	}
	normalized, err := normalizeIP(ip)
	if err != nil {
		return
	}
	s.investigationQueueMu.Lock()
	if _, ok := s.investigationQueued[normalized]; ok {
		s.investigationQueueMu.Unlock()
		return
	}
	s.investigationQueued[normalized] = struct{}{}
	s.investigationQueueMu.Unlock()
	select {
	case s.investigationQueue <- normalized:
	default:
		s.markInvestigationDone(normalized)
	}
}

func (s *Service) markInvestigationDone(ip string) {
	s.investigationQueueMu.Lock()
	defer s.investigationQueueMu.Unlock()
	delete(s.investigationQueued, ip)
}

func (s *Service) refreshInvestigation(ctx context.Context, ip string, force bool) (*model.IPInvestigation, error) {
	return s.ensureInvestigation(ctx, ip, nil, force)
}

func (s *Service) ensureInvestigation(ctx context.Context, ip string, extraUserAgents []string, force bool) (*model.IPInvestigation, error) {
	if s.investigator == nil {
		return nil, nil
	}
	normalized, err := normalizeIP(ip)
	if err != nil {
		return nil, err
	}
	investigation, found, err := s.store.GetInvestigation(ctx, normalized)
	if err != nil {
		return nil, err
	}
	shouldRefresh := force || !found
	if !shouldRefresh {
		return &investigation, nil
	}
	userAgents, err := s.store.ListRecentUserAgentsForIP(ctx, normalized, 12)
	if err != nil {
		return nil, err
	}
	userAgents = mergeUserAgents(userAgents, extraUserAgents)
	fresh, err := s.investigator.Investigate(ctx, normalized, userAgents)
	if err != nil {
		return nil, err
	}
	if err := s.store.SaveInvestigation(ctx, fresh); err != nil {
		return nil, err
	}
	return &fresh, nil
}

func spamhausStatusFromInvestigation(investigation *model.IPInvestigation) model.SpamhausStatus {
	if investigation == nil || investigation.Reputation == nil {
		return model.SpamhausStatusUnknown
	}
	if investigation.Reputation.SpamhausListed {
		return model.SpamhausStatusListed
	}
	if strings.TrimSpace(investigation.Reputation.Error) == "" {
		return model.SpamhausStatusClear
	}
	return model.SpamhausStatusUnknown
}

func forceSpamhausBlock(decision model.Decision) model.Decision {
	reasons := []string{"spamhaus_listed"}
	for _, reason := range decision.Reasons {
		reason = strings.TrimSpace(reason)
		if reason == "" || reason == "spamhaus_listed" {
			continue
		}
		reasons = append(reasons, reason)
	}
	return model.Decision{Action: model.DecisionActionBlock, Reasons: reasons}
}

func mergeUserAgents(first []string, second []string) []string {
	items := make([]string, 0, len(first)+len(second))
	seen := make(map[string]struct{}, len(first)+len(second))
	for _, group := range [][]string{first, second} {
		for _, value := range group {
			normalized := strings.TrimSpace(value)
			if normalized == "" {
				continue
			}
			if _, ok := seen[normalized]; ok {
				continue
			}
			seen[normalized] = struct{}{}
			items = append(items, normalized)
		}
	}
	return items
}

func (s *Service) readNewLines(ctx context.Context, source config.SourceConfig) ([]string, error) {
	info, err := os.Stat(source.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("stat source path %q: %w", source.Path, err)
	}
	inode := fileIdentity(info)
	size := info.Size()

	offset, found, err := s.store.GetSourceOffset(ctx, source.Name)
	if err != nil {
		return nil, err
	}
	if !found {
		start := int64(0)
		if source.InitialPosition == "end" {
			start = size
		}
		offset = model.SourceOffset{
			SourceName: source.Name,
			Path:       source.Path,
			Inode:      inode,
			Offset:     start,
			UpdatedAt:  time.Now().UTC(),
		}
		if err := s.store.SaveSourceOffset(ctx, offset); err != nil {
			return nil, err
		}
		if start >= size {
			return nil, nil
		}
	} else if offset.Inode != inode || size < offset.Offset {
		offset = model.SourceOffset{
			SourceName: source.Name,
			Path:       source.Path,
			Inode:      inode,
			Offset:     0,
			UpdatedAt:  time.Now().UTC(),
		}
	}

	file, err := os.Open(source.Path)
	if err != nil {
		return nil, fmt.Errorf("open source path %q: %w", source.Path, err)
	}
	defer file.Close()

	if _, err := file.Seek(offset.Offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek source path %q: %w", source.Path, err)
	}

	reader := bufio.NewReader(file)
	lines := make([]string, 0, source.BatchSize)
	currentOffset := offset.Offset

	for len(lines) < source.BatchSize {
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("read source path %q: %w", source.Path, err)
		}
		currentOffset += int64(len(line))
		lines = append(lines, strings.TrimRight(line, "\r\n"))
	}

	offset.Path = source.Path
	offset.Inode = inode
	offset.Offset = currentOffset
	offset.UpdatedAt = time.Now().UTC()
	if err := s.store.SaveSourceOffset(ctx, offset); err != nil {
		return nil, err
	}

	return lines, nil
}

func (s *Service) applyManualOverride(ctx context.Context, ip string, override model.ManualOverride, state model.IPStateStatus, actor string, reason string, backendAction string) error {
	normalized, err := normalizeIP(ip)
	if err != nil {
		return err
	}

	enforced := false
	var backendRecord *model.OPNsenseAction
	if s.blocker != nil {
		backendRecord = &model.OPNsenseAction{
			IP:        normalized,
			Action:    backendAction,
			CreatedAt: time.Now().UTC(),
		}
		switch override {
		case model.ManualOverrideForceBlock:
			result, callErr := s.blocker.AddIPIfMissing(ctx, normalized)
			if callErr != nil {
				backendRecord.Result = "error"
				backendRecord.Message = callErr.Error()
			} else {
				backendRecord.Result = result
				backendRecord.Message = reason
				enforced = true
			}
		case model.ManualOverrideForceAllow:
			result, callErr := s.blocker.RemoveIPIfPresent(ctx, normalized)
			if callErr != nil {
				backendRecord.Result = "error"
				backendRecord.Message = callErr.Error()
			} else {
				backendRecord.Result = result
				backendRecord.Message = reason
				enforced = true
			}
		}
	}

	current, err := s.store.SetManualOverride(ctx, normalized, override, state, reason)
	if err != nil {
		return err
	}
	if err := s.store.AddDecision(ctx, &model.DecisionRecord{
		EventID:    current.LastEventID,
		IP:         normalized,
		SourceName: current.LastSourceName,
		Kind:       "manual",
		Action:     actionForOverride(override),
		Reason:     reason,
		Actor:      defaultActor(actor),
		Enforced:   enforced,
		CreatedAt:  time.Now().UTC(),
	}); err != nil {
		return err
	}
	if backendRecord != nil {
		if err := s.store.AddBackendAction(ctx, backendRecord); err != nil {
			return err
		}
	}
	return nil
}

func normalizeIP(ip string) (string, error) {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return "", fmt.Errorf("invalid ip address %q", ip)
	}
	return parsed.String(), nil
}

func fileIdentity(info os.FileInfo) string {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
	}
	return fmt.Sprintf("fallback:%d:%d", info.ModTime().UnixNano(), info.Size())
}

func actionForOverride(override model.ManualOverride) model.DecisionAction {
	switch override {
	case model.ManualOverrideForceBlock:
		return model.DecisionActionBlock
	case model.ManualOverrideForceAllow:
		return model.DecisionActionAllow
	default:
		return model.DecisionActionNone
	}
}

func defaultActor(actor string) string {
	if strings.TrimSpace(actor) == "" {
		return "web-ui"
	}
	return strings.TrimSpace(actor)
}

func defaultReason(reason string, fallback string) string {
	if strings.TrimSpace(reason) == "" {
		return fallback
	}
	return strings.TrimSpace(reason)
}

func (s *Service) decorateDetails(ctx context.Context, details model.IPDetails) (model.IPDetails, error) {
	if details.State.IP != "" && details.Investigation == nil {
		investigation, found, err := s.store.GetInvestigation(ctx, details.State.IP)
		if err != nil {
			return model.IPDetails{}, err
		}
		if found {
			details.Investigation = &investigation
		}
	}
	details.OPNsense = s.resolveOPNsenseStatus(ctx, details.State)
	details.Actions = actionAvailability(details.State, details.OPNsense)
	return details, nil
}

func (s *Service) resolveOPNsenseStatus(ctx context.Context, state model.IPState) model.OPNsenseStatus {
	status := model.OPNsenseStatus{Configured: s.blocker != nil}
	if s.blocker == nil || state.IP == "" {
		return status
	}
	status.CheckedAt = time.Now().UTC()
	present, err := s.blocker.IsIPPresent(ctx, state.IP)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.Present = present
	return status
}

func actionAvailability(state model.IPState, backend model.OPNsenseStatus) model.ActionAvailability {
	present := false
	if backend.Configured && backend.Error == "" {
		present = backend.Present
	} else {
		present = state.State == model.IPStateBlocked || state.ManualOverride == model.ManualOverrideForceBlock
	}
	return model.ActionAvailability{
		CanBlock:         !present,
		CanUnblock:       present,
		CanClearOverride: state.ManualOverride != model.ManualOverrideNone,
	}
}

func collectUserAgents(events []model.Event) []string {
	items := make([]string, 0, len(events))
	for _, event := range events {
		if strings.TrimSpace(event.UserAgent) == "" {
			continue
		}
		items = append(items, event.UserAgent)
	}
	return items
}

func recentRowIPs(items []model.RecentIPRow) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, item.IP)
	}
	return result
}

func eventIPs(items []model.Event) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, item.ClientIP)
	}
	return result
}

func (s *Service) decorateEvents(ctx context.Context, items []model.Event) error {
	if len(items) == 0 {
		return nil
	}
	investigations, err := s.store.GetInvestigationsForIPs(ctx, eventIPs(items))
	if err != nil {
		return err
	}
	actionsByIP := make(map[string]model.ActionAvailability, len(items))
	for index := range items {
		ip := items[index].ClientIP
		if investigation, ok := investigations[ip]; ok {
			items[index].Bot = investigation.Bot
			items[index].SpamhausStatus = spamhausStatusFromInvestigation(&investigation)
		} else {
			items[index].SpamhausStatus = model.SpamhausStatusUnknown
			s.enqueueInvestigation(ip)
		}
		if _, ok := actionsByIP[ip]; !ok {
			state := model.IPState{
				IP:             ip,
				State:          items[index].CurrentState,
				ManualOverride: items[index].ManualOverride,
			}
			if state.State == "" {
				state.State = model.IPStateObserved
			}
			backend := s.resolveOPNsenseStatus(ctx, state)
			actionsByIP[ip] = actionAvailability(state, backend)
		}
		items[index].Actions = actionsByIP[ip]
	}
	return nil
}

func (s *Service) decorateOverviewTopIPs(ctx context.Context, overview *model.Overview) error {
	if overview == nil {
		return nil
	}
	ips := append([]string{}, topIPRowIPs(overview.TopIPsByEvents)...)
	ips = append(ips, topIPRowIPs(overview.TopBotIPsByEvents)...)
	ips = append(ips, topIPRowIPs(overview.TopNonBotIPsByEvents)...)
	ips = append(ips, topIPRowIPs(overview.TopIPsByTraffic)...)
	ips = append(ips, topIPRowIPs(overview.TopBotIPsByTraffic)...)
	ips = append(ips, topIPRowIPs(overview.TopNonBotIPsByTraffic)...)
	investigations, err := s.store.GetInvestigationsForIPs(ctx, ips)
	if err != nil {
		return err
	}
	decorateTopIPRows(overview.TopIPsByEvents, investigations, s.enqueueInvestigation)
	decorateTopIPRows(overview.TopBotIPsByEvents, investigations, s.enqueueInvestigation)
	decorateTopIPRows(overview.TopNonBotIPsByEvents, investigations, s.enqueueInvestigation)
	decorateTopIPRows(overview.TopIPsByTraffic, investigations, s.enqueueInvestigation)
	decorateTopIPRows(overview.TopBotIPsByTraffic, investigations, s.enqueueInvestigation)
	decorateTopIPRows(overview.TopNonBotIPsByTraffic, investigations, s.enqueueInvestigation)
	return nil
}

func decorateTopIPRows(items []model.TopIPRow, investigations map[string]model.IPInvestigation, enqueue func(string)) {
	for index := range items {
		if investigation, ok := investigations[items[index].IP]; ok {
			items[index].Bot = investigation.Bot
		} else {
			enqueue(items[index].IP)
		}
	}
}

func topIPRowIPs(items []model.TopIPRow) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, item.IP)
	}
	return result
}
