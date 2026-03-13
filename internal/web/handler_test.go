package web

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"git.dern.ovh/infrastructure/caddy-opnsense-blocker/internal/model"
)

func TestHandlerServesOverviewAndManualActions(t *testing.T) {
	t.Parallel()

	app := &stubApp{}
	handler := NewHandler(app)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/recent-ips?hours=24&limit=10", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected recent ip status: %d body=%s", recorder.Code, recorder.Body.String())
	}
	var recentIPs []model.RecentIPRow
	if err := json.Unmarshal(recorder.Body.Bytes(), &recentIPs); err != nil {
		t.Fatalf("decode recent ips payload: %v", err)
	}
	if len(recentIPs) != 1 || recentIPs[0].IP != "203.0.113.10" {
		t.Fatalf("unexpected recent ips payload: %+v", recentIPs)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/overview?hours=24&limit=10", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected overview status: %d", recorder.Code)
	}
	var overview model.Overview
	if err := json.Unmarshal(recorder.Body.Bytes(), &overview); err != nil {
		t.Fatalf("decode overview payload: %v", err)
	}
	if overview.TotalEvents != 1 || len(overview.RecentIPs) != 1 || len(overview.TopIPsByEvents) != 1 {
		t.Fatalf("unexpected overview payload: %+v", overview)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/overview?hours=24&limit=10&show_known_bots=false&show_allowed=false", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected filtered overview status: %d", recorder.Code)
	}
	if !app.lastOverviewOptions.ShowKnownBots || !app.lastOverviewOptions.ShowAllowed {
		t.Fatalf("overview should always use the unfiltered dashboard data: %+v", app.lastOverviewOptions)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/events?hours=24&limit=250&page=2&source=main&source=gitea&method=GET&method=POST&user_agent=present&user_agent=missing&status=4xx&status=403&state=review&state=blocked&bot_filter=known&bot_filter=possible&sort_by=user_agent&sort_dir=asc", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected filtered events status: %d", recorder.Code)
	}
	var eventPage model.EventPage
	if err := json.Unmarshal(recorder.Body.Bytes(), &eventPage); err != nil {
		t.Fatalf("decode event page payload: %v", err)
	}
	if eventPage.Page != 2 || !eventPage.HasPrev {
		t.Fatalf("unexpected event page payload: %+v", eventPage)
	}
	if eventPage.LastPage != 2 || eventPage.TotalItems != 251 || len(eventPage.Data) != len(eventPage.Items) {
		t.Fatalf("event page should expose tabulator pagination metadata: %+v", eventPage)
	}
	if app.lastEventOptions.Offset != 250 ||
		!reflect.DeepEqual(app.lastEventOptions.Sources, []string{"main", "gitea"}) ||
		!reflect.DeepEqual(app.lastEventOptions.Methods, []string{"GET", "POST"}) ||
		!reflect.DeepEqual(app.lastEventOptions.UserAgents, []string{"present", "missing"}) ||
		!reflect.DeepEqual(app.lastEventOptions.StatusFilters, []string{"4xx", "403"}) ||
		!reflect.DeepEqual(app.lastEventOptions.States, []string{string(model.IPStateReview), string(model.IPStateBlocked)}) ||
		!reflect.DeepEqual(app.lastEventOptions.BotFilters, []string{"known", "possible"}) ||
		app.lastEventOptions.SortBy != "user_agent" ||
		app.lastEventOptions.SortDesc ||
		app.lastEventOptions.ReviewOnly {
		t.Fatalf("event filter options were not forwarded correctly: %+v", app.lastEventOptions)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/ips/203.0.113.10/block", strings.NewReader(`{"reason":"test reason","actor":"tester"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected block status: %d body=%s", recorder.Code, recorder.Body.String())
	}
	if app.lastAction != "block:203.0.113.10:tester:test reason" {
		t.Fatalf("unexpected recorded action: %q", app.lastAction)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/ips/203.0.113.10/investigate", strings.NewReader(`{"actor":"tester"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected investigate status: %d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected overview page status: %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "Local-only review and enforcement console") {
		t.Fatalf("overview page did not render expected content")
	}
	if strings.Contains(recorder.Body.String(), "Show known bots") {
		t.Fatalf("overview page should no longer expose the known bots toggle")
	}
	if !strings.Contains(recorder.Body.String(), "Requests Log") {
		t.Fatalf("overview page should link to the requests log")
	}
	if !strings.Contains(recorder.Body.String(), "Activity") {
		t.Fatalf("overview page should expose the activity chart")
	}
	if !strings.Contains(recorder.Body.String(), "Methods") {
		t.Fatalf("overview page should expose the methods chart")
	}
	if !strings.Contains(recorder.Body.String(), "Bots") {
		t.Fatalf("overview page should expose the bots chart")
	}
	if !strings.Contains(recorder.Body.String(), "Top bot IPs by events") {
		t.Fatalf("overview page should expose the top bot IPs by events block")
	}
	if !strings.Contains(recorder.Body.String(), "Top non-bot IPs by traffic") {
		t.Fatalf("overview page should expose the split top IP traffic block")
	}
	if !strings.Contains(recorder.Body.String(), "Top sources by events") {
		t.Fatalf("overview page should expose the top sources block")
	}
	if !strings.Contains(recorder.Body.String(), "Top URLs by events") {
		t.Fatalf("overview page should expose the top URLs block")
	}
	if !strings.Contains(recorder.Body.String(), `/assets/chartjs/chart.umd.min.js`) {
		t.Fatalf("overview page should load local chart.js assets")
	}
	if !strings.Contains(recorder.Body.String(), `function mountDashboardChart(key, canvasId, config)`) {
		t.Fatalf("overview page should render the Chart.js dashboard helpers")
	}
	if !strings.Contains(recorder.Body.String(), "Loading…") {
		t.Fatalf("overview page should render stable loading placeholders")
	}
	if strings.Contains(recorder.Body.String(), "position: sticky") {
		t.Fatalf("overview page header should no longer be sticky")
	}
	if strings.Contains(recorder.Body.String(), "Review only") {
		t.Fatalf("overview page should not expose the review-only toggle anymore")
	}
	if strings.Contains(recorder.Body.String(), "Auto refresh") {
		t.Fatalf("overview page should not expose requests log controls")
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/queries", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMovedPermanently {
		t.Fatalf("unexpected legacy query log redirect status: %d", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "/requests" {
		t.Fatalf("unexpected redirect location: %q", location)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/requests", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected requests log page status: %d", recorder.Code)
	}
	queryLogBody := recorder.Body.String()
	if !strings.Contains(queryLogBody, "Filters, pagination, and columns") {
		t.Fatalf("requests log page should expose the collapsible controls panel")
	}
	if !strings.Contains(queryLogBody, `<select id="source-filter" multiple`) || !strings.Contains(queryLogBody, `<option value="main">main</option>`) {
		t.Fatalf("requests log page should expose a multi-select source filter with configured sources")
	}
	if !strings.Contains(queryLogBody, `<select id="method-filter" multiple`) || !strings.Contains(queryLogBody, `<option value="POST">POST</option>`) {
		t.Fatalf("requests log page should expose a multi-select method filter")
	}
	if !strings.Contains(queryLogBody, `<select id="status-filter" multiple`) || !strings.Contains(queryLogBody, `<option value="4xx">4xx</option>`) {
		t.Fatalf("requests log page should expose a structured multi-select HTTP status filter")
	}
	if !strings.Contains(queryLogBody, `<select id="state-filter" multiple`) || !strings.Contains(queryLogBody, `<select id="bot-filter" multiple`) {
		t.Fatalf("requests log page should expose multi-select state and bot filters")
	}
	if !strings.Contains(queryLogBody, `<select id="user-agent-filter" multiple`) || !strings.Contains(queryLogBody, `<option value="present">Present</option>`) {
		t.Fatalf("requests log page should expose a multi-select user-agent presence filter")
	}
	if !strings.Contains(queryLogBody, "Rows per page") {
		t.Fatalf("requests log page should expose pagination settings")
	}
	if !strings.Contains(queryLogBody, `<option value="25">25</option>`) {
		t.Fatalf("requests log page should expose the 25 rows per page option")
	}
	if !strings.Contains(queryLogBody, `id="column-source"`) || !strings.Contains(queryLogBody, `id="column-reason"`) || !strings.Contains(queryLogBody, `id="column-user_agent"`) {
		t.Fatalf("requests log page should expose column visibility controls")
	}
	if !strings.Contains(queryLogBody, `hidden: !isColumnVisible('method')`) || !strings.Contains(queryLogBody, `hidden: !isColumnVisible('actions')`) {
		t.Fatalf("requests log page should initialize optional columns from saved visibility preferences")
	}
	if strings.Contains(queryLogBody, `id="controls-summary"`) {
		t.Fatalf("requests log page should no longer expose the active filters summary line")
	}
	if !strings.Contains(queryLogBody, `<table id="requests-table">`) {
		t.Fatalf("requests log page should render a real table element")
	}
	if !strings.Contains(queryLogBody, `function applySnapshot(payload, options)`) || !strings.Contains(queryLogBody, `new EventSource(buildEventsURL('/api/events/stream', { once: false }))`) || !strings.Contains(queryLogBody, `async function loadSnapshotOnce(options)`) {
		t.Fatalf("requests log page should use snapshot-based SSE live updates")
	}
	if !strings.Contains(queryLogBody, `new simpleDatatables.DataTable('#requests-table'`) || !strings.Contains(queryLogBody, `.datatable-table`) {
		t.Fatalf("requests log page should use simple-datatables")
	}
	if !strings.Contains(queryLogBody, "Live updates") {
		t.Fatalf("requests log page should expose the live updates toggle")
	}
	if !strings.Contains(queryLogBody, `/assets/simple-datatables/simple-datatables.js`) || !strings.Contains(queryLogBody, `/assets/simple-datatables/style.css`) {
		t.Fatalf("requests log page should load local simple-datatables assets")
	}
	if strings.Contains(queryLogBody, `/assets/tabulator/tabulator.min.js`) || strings.Contains(queryLogBody, `/assets/tabulator/tabulator_midnight.min.css`) {
		t.Fatalf("requests log page should no longer load tabulator assets")
	}
	if !strings.Contains(queryLogBody, `.status-code`) || strings.Contains(queryLogBody, `.status-pill`) {
		t.Fatalf("requests log page should use the simplified status styling")
	}
	if !strings.Contains(queryLogBody, `function actionIconSVG(kind)`) || strings.Contains(queryLogBody, `🔓`) || strings.Contains(queryLogBody, `⛔`) {
		t.Fatalf("requests log page should use compact SVG action icons")
	}
	if !strings.Contains(queryLogBody, `.table-shell`) || !strings.Contains(queryLogBody, `.datatable-wrapper`) {
		t.Fatalf("requests log page should style the simple-datatables wrapper")
	}
	if !strings.Contains(queryLogBody, "Source") || !strings.Contains(queryLogBody, "Bots") || !strings.Contains(queryLogBody, "HTTP status") {
		t.Fatalf("requests log page should expose source, bot, and status filters")
	}
	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/assets/simple-datatables/simple-datatables.js", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.Len() == 0 {
		t.Fatalf("simple-datatables script should be served locally: status=%d len=%d", recorder.Code, recorder.Body.Len())
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/assets/simple-datatables/style.css", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.Len() == 0 {
		t.Fatalf("simple-datatables stylesheet should be served locally: status=%d len=%d", recorder.Code, recorder.Body.Len())
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/assets/chartjs/chart.umd.min.js", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.Len() == 0 {
		t.Fatalf("chart.js asset should be served locally: status=%d len=%d", recorder.Code, recorder.Body.Len())
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/ips/203.0.113.10?back=%2Frequests%3Fpage%3D2", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected ip details page status: %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `data-ip="203.0.113.10"`) {
		t.Fatalf("ip details page did not expose expected data-ip attribute: %s", body)
	}
	if !strings.Contains(body, `/assets/tabulator/tabulator.min.js`) || !strings.Contains(body, `/assets/tabulator/tabulator_midnight.min.css`) {
		t.Fatalf("ip details page should load local tabulator assets")
	}
	if !strings.Contains(body, `id="decisions-table"`) || !strings.Contains(body, `id="events-table"`) || !strings.Contains(body, `id="backend-table"`) {
		t.Fatalf("ip details page should expose tabulator mount points for all detail lists")
	}
	if !strings.Contains(body, `function upsertDetailTable(key, targetId, columns, rows, emptyText, options)`) {
		t.Fatalf("ip details page should use Tabulator for detail lists")
	}
	if strings.Contains(body, `id="decisions-body"`) || strings.Contains(body, `id="events-body"`) || strings.Contains(body, `id="backend-body"`) {
		t.Fatalf("ip details page should no longer render raw table body placeholders")
	}
	if strings.Contains(body, `const ip = "\"203.0.113.10\"";`) {
		t.Fatalf("ip details page still renders a doubly quoted IP")
	}
	if !strings.Contains(body, `href="/requests?page=2"`) {
		t.Fatalf("ip details page should preserve the calling page in its back link")
	}
	if strings.Contains(body, `refresh().then(() => investigate());`) {
		t.Fatalf("ip details page should not auto-refresh investigation on load")
	}
	if strings.Contains(body, "position: sticky") {
		t.Fatalf("ip details page header should no longer be sticky")
	}
	investigationIndex := strings.Index(body, "<h2>Investigation</h2>")
	decisionsIndex := strings.Index(body, "<h2>Decisions</h2>")
	requestsIndex := strings.Index(body, "<h2>Requests from this IP</h2>")
	if investigationIndex == -1 || decisionsIndex == -1 || requestsIndex == -1 {
		t.Fatalf("ip details page is missing expected sections")
	}
	if !(investigationIndex < decisionsIndex && decisionsIndex < requestsIndex) {
		t.Fatalf("expected Decisions block right after Investigation block")
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/ips/203.0.113.10?back=https://evil.example/steal", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected ip details page status: %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `href="/"`) {
		t.Fatalf("ip details page should reject unsafe back targets")
	}
}

func TestHandlerStreamsEventsOverSSE(t *testing.T) {
	t.Parallel()

	app := &stubApp{stream: make(chan model.Event, 1)}
	server := httptest.NewServer(NewHandler(app))
	defer server.Close()

	request, err := http.NewRequest(http.MethodGet, server.URL+"/api/events/stream?once=true", nil)
	if err != nil {
		t.Fatalf("build stream request: %v", err)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("call stream endpoint: %v", err)
	}
	defer response.Body.Close()

	if contentType := response.Header.Get("Content-Type"); !strings.Contains(contentType, "text/event-stream") {
		t.Fatalf("unexpected content type: %q", contentType)
	}

	reader := bufio.NewReader(response.Body)
	seenEvent := false
	seenPayload := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatalf("read stream: %v", readErr)
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "event: snapshot" {
			seenEvent = true
			continue
		}
		if strings.HasPrefix(trimmed, "data: ") {
			seenPayload = strings.Contains(trimmed, `"items"`) && strings.Contains(trimmed, `"last_page"`) && strings.Contains(trimmed, `"total_items"`)
			if seenPayload {
				break
			}
		}
	}
	if !seenEvent || !seenPayload {
		t.Fatalf("stream did not emit the expected SSE payload")
	}
}

type stubApp struct {
	lastAction          string
	lastOverviewOptions model.OverviewOptions
	lastEventOptions    model.EventListOptions
	stream              chan model.Event
}

func (s *stubApp) CountEvents(context.Context, time.Time, model.EventListOptions) (int64, error) {
	return 251, nil
}

func (s *stubApp) SubscribeEvents(context.Context) <-chan model.Event {
	if s.stream == nil {
		s.stream = make(chan model.Event)
	}
	return s.stream
}

func (s *stubApp) ListSourceNames() []string {
	return []string{"gitea", "main"}
}

func (s *stubApp) GetOverview(_ context.Context, _ time.Time, _ int, options model.OverviewOptions) (model.Overview, error) {
	s.lastOverviewOptions = options
	now := time.Now().UTC()
	return model.Overview{
		TotalEvents: 1,
		TotalIPs:    1,
		BlockedIPs:  1,
		ActivityBuckets: []model.ActivityBucket{{
			BucketStart: now.Add(-10 * time.Minute),
			TotalEvents: 1,
			Sources: []model.ActivitySourceCount{{
				SourceName: "main",
				Events:     1,
			}},
		}},
		Methods: []model.MethodBreakdownRow{{Method: "GET", Events: 1}},
		Bots:    []model.BotBreakdownRow{{Key: "non_bot", Label: "Non-bot", Events: 1}},
		TopIPsByEvents: []model.TopIPRow{{
			IP:           "203.0.113.10",
			Events:       3,
			TrafficBytes: 4096,
			LastSeenAt:   now,
			Bot:          &model.BotMatch{Name: "Googlebot", ProviderID: "google_official", Verified: true},
		}},
		TopBotIPsByEvents: []model.TopIPRow{{
			IP:           "203.0.113.10",
			Events:       3,
			TrafficBytes: 4096,
			LastSeenAt:   now,
			Bot:          &model.BotMatch{Name: "Googlebot", ProviderID: "google_official", Verified: true},
		}},
		TopNonBotIPsByEvents: []model.TopIPRow{{
			IP:           "198.51.100.20",
			Events:       2,
			TrafficBytes: 2048,
			LastSeenAt:   now,
		}},
		TopIPsByTraffic: []model.TopIPRow{{
			IP:           "203.0.113.10",
			Events:       3,
			TrafficBytes: 4096,
			LastSeenAt:   now,
			Bot:          &model.BotMatch{Name: "Googlebot", ProviderID: "google_official", Verified: true},
		}},
		TopBotIPsByTraffic: []model.TopIPRow{{
			IP:           "203.0.113.10",
			Events:       3,
			TrafficBytes: 4096,
			LastSeenAt:   now,
			Bot:          &model.BotMatch{Name: "Googlebot", ProviderID: "google_official", Verified: true},
		}},
		TopNonBotIPsByTraffic: []model.TopIPRow{{
			IP:           "198.51.100.20",
			Events:       2,
			TrafficBytes: 2048,
			LastSeenAt:   now,
		}},
		TopSources: []model.TopSourceRow{{
			SourceName:   "main",
			Events:       3,
			TrafficBytes: 4096,
			LastSeenAt:   now,
		}},
		TopURLs: []model.TopURLRow{{
			Host:         "example.test",
			URI:          "/wp-login.php",
			Events:       3,
			TrafficBytes: 4096,
			LastSeenAt:   now,
		}},
		RecentIPs: []model.IPState{{
			IP:             "203.0.113.10",
			State:          model.IPStateBlocked,
			ManualOverride: model.ManualOverrideNone,
			TotalEvents:    1,
			LastSeenAt:     now,
		}},
		RecentEvents: []model.Event{{
			ID:             1,
			SourceName:     "main",
			ClientIP:       "203.0.113.10",
			OccurredAt:     now,
			Method:         http.MethodGet,
			URI:            "/wp-login.php",
			Host:           "example.test",
			Status:         http.StatusNotFound,
			Decision:       model.DecisionActionBlock,
			CurrentState:   model.IPStateBlocked,
			DecisionReason: "php_path",
			Actions:        model.ActionAvailability{CanUnblock: true},
			Bot:            &model.BotMatch{Name: "Googlebot", ProviderID: "google_official", Verified: true},
		}},
	}, nil
}

func (s *stubApp) ListEvents(ctx context.Context, _ time.Time, limit int, options model.EventListOptions) ([]model.Event, error) {
	s.lastEventOptions = options
	overview, _ := s.GetOverview(ctx, time.Time{}, limit, model.OverviewOptions{ShowKnownBots: true, ShowAllowed: true})
	items := overview.RecentEvents
	if limit > 1 {
		items = append(items, model.Event{
			ID:           2,
			SourceName:   "main",
			ClientIP:     "198.51.100.20",
			OccurredAt:   time.Now().UTC().Add(-time.Minute),
			Method:       http.MethodPost,
			URI:          "/xmlrpc.php",
			Host:         "example.test",
			Status:       http.StatusNotFound,
			CurrentState: model.IPStateReview,
			Actions:      model.ActionAvailability{CanBlock: true},
		})
	}
	return items, nil
}

func (s *stubApp) ListIPs(ctx context.Context, limit int, state string) ([]model.IPState, error) {
	overview, _ := s.GetOverview(ctx, time.Time{}, limit, model.OverviewOptions{ShowKnownBots: true, ShowAllowed: true})
	return overview.RecentIPs, nil
}

func (s *stubApp) ListRecentIPs(ctx context.Context, since time.Time, limit int) ([]model.RecentIPRow, error) {
	_ = ctx
	_ = since
	_ = limit
	now := time.Now().UTC()
	return []model.RecentIPRow{{
		IP:         "203.0.113.10",
		SourceName: "main",
		State:      model.IPStateBlocked,
		Events:     3,
		LastSeenAt: now,
		Reason:     "php_path",
		Actions:    model.ActionAvailability{CanUnblock: true},
	}}, nil
}

func (s *stubApp) GetIPDetails(context.Context, string) (model.IPDetails, error) {
	now := time.Now().UTC()
	return model.IPDetails{
		State: model.IPState{
			IP:             "203.0.113.10",
			State:          model.IPStateBlocked,
			ManualOverride: model.ManualOverrideNone,
			TotalEvents:    1,
			LastSeenAt:     now,
		},
		RecentEvents:   []model.Event{{ID: 1, ClientIP: "203.0.113.10", OccurredAt: now, Decision: model.DecisionActionBlock}},
		Decisions:      []model.DecisionRecord{{ID: 1, IP: "203.0.113.10", Action: model.DecisionActionBlock, CreatedAt: now}},
		BackendActions: []model.OPNsenseAction{{ID: 1, IP: "203.0.113.10", Action: "block", Result: "added", CreatedAt: now}},
		OPNsense:       model.OPNsenseStatus{Configured: true, Present: true, CheckedAt: now},
		Actions:        model.ActionAvailability{CanUnblock: true},
		Investigation:  &model.IPInvestigation{IP: "203.0.113.10", UpdatedAt: now},
	}, nil
}

func (s *stubApp) InvestigateIP(context.Context, string) (model.IPDetails, error) {
	return s.GetIPDetails(context.Background(), "203.0.113.10")
}

func (s *stubApp) ForceBlock(_ context.Context, ip string, actor string, reason string) error {
	s.lastAction = "block:" + ip + ":" + actor + ":" + reason
	return nil
}

func (s *stubApp) ForceAllow(_ context.Context, ip string, actor string, reason string) error {
	s.lastAction = "allow:" + ip + ":" + actor + ":" + reason
	return nil
}

func (s *stubApp) ClearOverride(_ context.Context, ip string, actor string, reason string) error {
	s.lastAction = "reset:" + ip + ":" + actor + ":" + reason
	return nil
}
