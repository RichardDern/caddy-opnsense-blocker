export const RECENT_HOURS = 24

export const DEFAULT_FILTERS = Object.freeze({
  source: [],
  method: [],
  status: [],
  spamhaus: [],
  state: [],
  bot: [],
  userAgent: [],
})

export const DEFAULT_VISIBLE_COLUMNS = Object.freeze({
  method: true,
  source: true,
  user_agent: false,
  status: true,
  spamhaus: true,
  state: true,
  reason: true,
  actions: true,
})

export const METHOD_OPTIONS = [
  'GET',
  'POST',
  'HEAD',
  'PUT',
  'PATCH',
  'DELETE',
  'OPTIONS',
  'PROPFIND',
  'OTHER',
]

export const STATUS_OPTIONS = [
  { label: 'Class', options: ['2xx', '3xx', '4xx', '5xx'] },
  { label: 'Common client errors', options: ['400', '401', '403', '404', '405', '408', '410', '429'] },
  { label: 'Common server errors', options: ['500', '502', '503', '504'] },
]

export const STATE_OPTIONS = ['observed', 'review', 'blocked', 'allowed']
export const SPAMHAUS_OPTIONS = [
  { value: 'listed', label: 'Listed' },
  { value: 'clear', label: 'Not listed' },
  { value: 'unknown', label: 'Unknown' },
]
export const BOT_OPTIONS = [
  { value: 'known', label: 'Known bots' },
  { value: 'possible', label: 'Possible bots' },
  { value: 'any', label: 'Any bot' },
  { value: 'non-bot', label: 'Non-bots' },
]
export const USER_AGENT_OPTIONS = [
  { value: 'present', label: 'Present' },
  { value: 'missing', label: 'Missing' },
]
export const PAGE_SIZE_OPTIONS = ['25', '50', '100', '200']

const PREF_KEYS = Object.freeze({
  source: 'cob.requests.source',
  method: 'cob.requests.method',
  status: 'cob.requests.status',
  spamhaus: 'cob.requests.spamhaus',
  state: 'cob.requests.state',
  bot: 'cob.requests.botFilter',
  userAgent: 'cob.requests.userAgent',
  pageSize: 'cob.requests.pageSizeTabulator',
  liveUpdates: 'cob.requests.liveUpdates',
  panelOpen: 'cob.requests.panelOpen',
  sortField: 'cob.requests.sortField',
  sortDir: 'cob.requests.sortDirTabulator',
  visibleColumns: 'cob.requests.visibleColumns',
})

const formatter = new Intl.DateTimeFormat(undefined, {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
})

function uniqueStrings(values) {
  const seen = new Set()
  const items = []
  for (const raw of Array.isArray(values) ? values : []) {
    const value = String(raw || '').trim()
    if (!value || seen.has(value)) {
      continue
    }
    seen.add(value)
    items.push(value)
  }
  return items
}

function loadArrayPreference(key, fallback = []) {
  try {
    const raw = localStorage.getItem(key)
    if (!raw) {
      return [...fallback]
    }
    return uniqueStrings(JSON.parse(raw))
  } catch {
    return [...fallback]
  }
}

function saveArrayPreference(key, value) {
  try {
    localStorage.setItem(key, JSON.stringify(uniqueStrings(value)))
  } catch {
  }
}

function loadBooleanPreference(key, fallback = false) {
  try {
    const raw = localStorage.getItem(key)
    return raw === null ? fallback : raw === 'true'
  } catch {
    return fallback
  }
}

function saveBooleanPreference(key, value) {
  try {
    localStorage.setItem(key, value ? 'true' : 'false')
  } catch {
  }
}

function loadStringPreference(key, fallback = '') {
  try {
    const raw = localStorage.getItem(key)
    return raw === null ? fallback : raw
  } catch {
    return fallback
  }
}

function saveStringPreference(key, value) {
  try {
    localStorage.setItem(key, String(value))
  } catch {
  }
}

function loadVisibleColumns() {
  try {
    const raw = localStorage.getItem(PREF_KEYS.visibleColumns)
    if (!raw) {
      return { ...DEFAULT_VISIBLE_COLUMNS }
    }
    const parsed = JSON.parse(raw)
    return { ...DEFAULT_VISIBLE_COLUMNS, ...(parsed && typeof parsed === 'object' ? parsed : {}) }
  } catch {
    return { ...DEFAULT_VISIBLE_COLUMNS }
  }
}

export function saveVisibleColumns(visibleColumns) {
  try {
    localStorage.setItem(PREF_KEYS.visibleColumns, JSON.stringify({ ...DEFAULT_VISIBLE_COLUMNS, ...visibleColumns }))
  } catch {
  }
}

function parseArrayParam(params, key) {
  return uniqueStrings(params.getAll(key))
}

function parsePositiveInt(raw, fallback) {
  const value = Number.parseInt(String(raw || ''), 10)
  return Number.isFinite(value) && value > 0 ? value : fallback
}

function normalizeSortField(raw) {
  const value = String(raw || '').trim()
  const allowed = new Set(['time', 'ip', 'method', 'source', 'request', 'user_agent', 'status', 'spamhaus', 'state', 'reason'])
  return allowed.has(value) ? value : 'time'
}

function normalizeSortDir(raw, fallback = 'desc') {
  const value = String(raw || '').trim().toLowerCase()
  return value === 'asc' ? 'asc' : value === 'desc' ? 'desc' : fallback
}

export function loadInitialState(availableSources = []) {
  const params = new URLSearchParams(window.location.search)
  const sourceFilter = parseArrayParam(params, 'source')
  const filters = {
    source: sourceFilter.length > 0 ? sourceFilter : loadArrayPreference(PREF_KEYS.source),
    method: parseArrayParam(params, 'method').length > 0 ? parseArrayParam(params, 'method') : loadArrayPreference(PREF_KEYS.method),
    status: parseArrayParam(params, 'status').length > 0 ? parseArrayParam(params, 'status') : loadArrayPreference(PREF_KEYS.status),
    spamhaus: parseArrayParam(params, 'spamhaus').length > 0 ? parseArrayParam(params, 'spamhaus') : loadArrayPreference(PREF_KEYS.spamhaus),
    state: parseArrayParam(params, 'state').length > 0 ? parseArrayParam(params, 'state') : loadArrayPreference(PREF_KEYS.state),
    bot: parseArrayParam(params, 'bot_filter').length > 0 ? parseArrayParam(params, 'bot_filter') : loadArrayPreference(PREF_KEYS.bot),
    userAgent: parseArrayParam(params, 'user_agent').length > 0 ? parseArrayParam(params, 'user_agent') : loadArrayPreference(PREF_KEYS.userAgent),
  }
  filters.source = filters.source.filter(value => availableSources.length === 0 || availableSources.includes(value))

  const pageSizeParam = params.get('page_size')
  const pageSize = PAGE_SIZE_OPTIONS.includes(String(pageSizeParam || ''))
    ? String(pageSizeParam)
    : loadStringPreference(PREF_KEYS.pageSize, '25') || '25'

  return {
    filters,
    visibleColumns: loadVisibleColumns(),
    pageSize: PAGE_SIZE_OPTIONS.includes(pageSize) ? pageSize : '25',
    liveUpdates: params.get('live') === '1' ? true : params.get('live') === '0' ? false : loadBooleanPreference(PREF_KEYS.liveUpdates, false),
    panelOpen: false,
    sortBy: normalizeSortField(params.get('sort_by') || loadStringPreference(PREF_KEYS.sortField, 'time')),
    sortDir: normalizeSortDir(params.get('sort_dir') || loadStringPreference(PREF_KEYS.sortDir, 'desc')),
    page: parsePositiveInt(params.get('page'), 1),
  }
}

export function saveFilterPreferences(filters) {
  saveArrayPreference(PREF_KEYS.source, filters.source)
  saveArrayPreference(PREF_KEYS.method, filters.method)
  saveArrayPreference(PREF_KEYS.status, filters.status)
  saveArrayPreference(PREF_KEYS.spamhaus, filters.spamhaus)
  saveArrayPreference(PREF_KEYS.state, filters.state)
  saveArrayPreference(PREF_KEYS.bot, filters.bot)
  saveArrayPreference(PREF_KEYS.userAgent, filters.userAgent)
}

export function saveViewPreferences(state) {
  saveStringPreference(PREF_KEYS.pageSize, state.pageSize)
  saveBooleanPreference(PREF_KEYS.liveUpdates, state.liveUpdates)
  saveStringPreference(PREF_KEYS.sortField, state.sortBy)
  saveStringPreference(PREF_KEYS.sortDir, state.sortDir)
  saveVisibleColumns(state.visibleColumns)
}

export function cloneFilters(filters) {
  return {
    source: [...(filters.source || [])],
    method: [...(filters.method || [])],
    status: [...(filters.status || [])],
    spamhaus: [...(filters.spamhaus || [])],
    state: [...(filters.state || [])],
    bot: [...(filters.bot || [])],
    userAgent: [...(filters.userAgent || [])],
  }
}

export function buildRequestsURL(state) {
  const params = new URLSearchParams()
  for (const value of state.filters.source) params.append('source', value)
  for (const value of state.filters.method) params.append('method', value)
  for (const value of state.filters.status) params.append('status', value)
  for (const value of state.filters.spamhaus) params.append('spamhaus', value)
  for (const value of state.filters.state) params.append('state', value)
  for (const value of state.filters.bot) params.append('bot_filter', value)
  for (const value of state.filters.userAgent) params.append('user_agent', value)
  if (state.sortBy && state.sortBy !== 'time') {
    params.set('sort_by', state.sortBy)
  }
  if (state.sortDir && state.sortDir !== 'desc') {
    params.set('sort_dir', state.sortDir)
  }
  if (String(state.pageSize || '25') !== '25') {
    params.set('page_size', String(state.pageSize))
  }
  if (Number(state.page || 1) > 1) {
    params.set('page', String(state.page))
  }
  if (state.liveUpdates) {
    params.set('live', '1')
  }
  const query = params.toString()
  return query ? `/requests?${query}` : '/requests'
}

export function syncRequestsURL(state, replace = true) {
  const next = buildRequestsURL(state)
  if (replace) {
    window.history.replaceState({}, '', next)
  } else {
    window.history.pushState({}, '', next)
  }
}

export function buildEventsURL(state, stream = false) {
  const params = new URLSearchParams()
  params.set('hours', String(RECENT_HOURS))
  params.set('limit', String(state.pageSize))
  params.set('page', String(state.page))
  params.set('sort_by', state.sortBy)
  params.set('sort_dir', state.sortDir)
  for (const value of state.filters.source) params.append('source', value)
  for (const value of state.filters.method) params.append('method', value)
  for (const value of state.filters.status) params.append('status', value)
  for (const value of state.filters.spamhaus) params.append('spamhaus', value)
  for (const value of state.filters.state) params.append('state', value)
  for (const value of state.filters.bot) params.append('bot_filter', value)
  for (const value of state.filters.userAgent) params.append('user_agent', value)
  return `${stream ? '/api/events/stream' : '/api/events'}?${params.toString()}`
}

export function buildIPDetailsHref(ip, state) {
  return `/ips/${encodeURIComponent(ip)}?back=${encodeURIComponent(buildRequestsURL(state))}`
}

export function nextSortState(currentField, currentDir, field) {
  if (field === currentField) {
    return { field, dir: currentDir === 'asc' ? 'desc' : 'asc' }
  }
  return { field, dir: field === 'time' || field === 'status' ? 'desc' : 'asc' }
}

export function formatDate(value) {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '—'
  }
  return formatter.format(date)
}

export function methodClass(value) {
  switch (String(value || '').toUpperCase()) {
    case 'GET': return 'get'
    case 'POST': return 'post'
    case 'HEAD': return 'head'
    default: return 'other'
  }
}

export function statusCodeClass(value) {
  const code = Number(value || 0)
  if (code >= 500) {
    return 'server-error'
  }
  if (code >= 400) {
    return 'client-error'
  }
  return ''
}

export function spamhausLabel(value) {
  switch (String(value || '').trim().toLowerCase()) {
    case 'listed':
      return 'Yes'
    case 'clear':
      return 'No'
    default:
      return '—'
  }
}

export function spamhausClass(value) {
  switch (String(value || '').trim().toLowerCase()) {
    case 'listed':
      return 'listed'
    case 'clear':
      return 'clear'
    default:
      return 'unknown'
  }
}

export function botChipVisual(bot) {
  const candidate = String((bot || {}).provider_id || (bot || {}).name || '').toLowerCase()
  const catalog = [
    { match: ['google'], short: 'G', className: 'google' },
    { match: ['bing', 'microsoft'], short: 'B', className: 'bing' },
    { match: ['apple'], short: 'A', className: 'apple' },
    { match: ['facebook', 'meta'], short: 'M', className: 'meta' },
    { match: ['duckduckgo', 'duckduckbot'], short: 'D', className: 'duckduckgo' },
    { match: ['gptbot', 'openai'], short: 'O', className: 'openai' },
    { match: ['claudebot', 'anthropic'], short: 'C', className: 'anthropic' },
    { match: ['perplexity'], short: 'P', className: 'perplexity' },
    { match: ['semrush'], short: 'S', className: 'semrush' },
    { match: ['yandex'], short: 'Y', className: 'yandex' },
    { match: ['baidu'], short: 'B', className: 'baidu' },
    { match: ['bytespider', 'tiktok'], short: 'T', className: 'bytespider' },
  ]
  for (const entry of catalog) {
    if (entry.match.some(fragment => candidate.includes(fragment))) {
      return entry
    }
  }
  const name = String((bot || {}).name || '').trim()
  return { short: (name[0] || '?').toUpperCase(), className: 'generic' }
}

export function botChipClasses(bot) {
  const visual = botChipVisual(bot)
  return ['bot-chip', visual.className, bot?.verified ? 'verified' : 'hint']
}

export function botChipTitle(bot) {
  if (!bot) {
    return ''
  }
  return `${bot.name || 'Bot'}${bot.verified ? '' : ' (possible)'}`
}
