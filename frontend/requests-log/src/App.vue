<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import RequestsPager from './components/RequestsPager.vue'
import RequestsTable from './components/RequestsTable.vue'
import {
  BOT_OPTIONS,
  DEFAULT_FILTERS,
  DEFAULT_VISIBLE_COLUMNS,
  METHOD_OPTIONS,
  PAGE_SIZE_OPTIONS,
  SPAMHAUS_OPTIONS,
  STATE_OPTIONS,
  STATUS_OPTIONS,
  USER_AGENT_OPTIONS,
  buildEventsURL,
  buildIPDetailsHref,
  cloneFilters,
  loadInitialState,
  nextSortState,
  saveFilterPreferences,
  saveViewPreferences,
  syncRequestsURL,
} from './lib/requests-log'

const props = defineProps({
  sources: { type: Array, default: () => [] },
})

const initial = loadInitialState(props.sources)
const filterForm = reactive(cloneFilters(initial.filters))
const activeFilters = reactive(cloneFilters(initial.filters))
const visibleColumns = reactive({ ...DEFAULT_VISIBLE_COLUMNS, ...initial.visibleColumns })

const pageSize = ref(initial.pageSize)
const liveUpdates = ref(initial.liveUpdates)
const panelOpen = ref(initial.panelOpen)
const sortBy = ref(initial.sortBy)
const sortDir = ref(initial.sortDir)
const currentPage = ref(initial.page)
const items = ref([])
const totalItems = ref(0)
const lastPage = ref(1)
const loading = ref(false)
const statusMessage = ref('')
const loadError = ref('')
let liveSource = null

const pagerPageSize = computed(() => Math.max(1, Number.parseInt(pageSize.value, 10) || 25))

const tableState = computed(() => ({
  filters: cloneFilters(activeFilters),
  pageSize: pagerPageSize.value,
  page: currentPage.value,
  sortBy: sortBy.value,
  sortDir: sortDir.value,
  liveUpdates: liveUpdates.value,
  panelOpen: panelOpen.value,
  visibleColumns: { ...visibleColumns },
}))

function syncUrl() {
  syncRequestsURL({
    filters: activeFilters,
    pageSize: pageSize.value,
    page: currentPage.value,
    sortBy: sortBy.value,
    sortDir: sortDir.value,
    liveUpdates: liveUpdates.value,
  })
}

function savePreferences() {
  saveFilterPreferences(activeFilters)
  saveViewPreferences({
    pageSize: pageSize.value,
    liveUpdates: liveUpdates.value,
    panelOpen: panelOpen.value,
    sortBy: sortBy.value,
    sortDir: sortDir.value,
    visibleColumns,
  })
}

function applySnapshot(payload, { resetPage = false } = {}) {
  const nextItems = Array.isArray(payload?.items) ? payload.items : Array.isArray(payload?.data) ? payload.data : []
  items.value = nextItems
  totalItems.value = Number(payload?.total_items || 0)
  lastPage.value = Math.max(1, Number(payload?.last_page || 1))
  if (resetPage) {
    currentPage.value = 1
  } else if (Number(payload?.page || 0) > 0) {
    currentPage.value = Number(payload.page)
  }
  if (currentPage.value > lastPage.value) {
    currentPage.value = lastPage.value
  }
  if (currentPage.value < 1) {
    currentPage.value = 1
  }
  loadError.value = ''
  statusMessage.value = ''
  syncUrl()
}

async function loadSnapshot({ resetPage = false, silent = false } = {}) {
  if (!silent) {
    loading.value = true
    statusMessage.value = ''
  }
  try {
    const response = await fetch(buildEventsURL(tableState.value, false), {
      headers: { Accept: 'application/json' },
    })
    const payload = await response.json().catch(() => ({}))
    if (!response.ok) {
      throw new Error(payload.error || 'Unable to load requests.')
    }
    applySnapshot(payload, { resetPage })
  } catch (error) {
    loadError.value = String(error?.message || error || 'Unable to load requests.')
    statusMessage.value = loadError.value
  } finally {
    loading.value = false
  }
}

function disconnectLiveStream() {
  if (liveSource) {
    liveSource.close()
    liveSource = null
  }
}

function restartLiveStream() {
  disconnectLiveStream()
  if (!liveUpdates.value || typeof EventSource === 'undefined') {
    return
  }
  liveSource = new EventSource(buildEventsURL(tableState.value, true))
  liveSource.addEventListener('snapshot', event => {
    try {
      const payload = JSON.parse(event.data)
      applySnapshot(payload)
    } catch {
      statusMessage.value = 'Unable to process live update.'
    }
  })
  liveSource.onerror = () => {
    statusMessage.value = 'Live updates disconnected. Retrying…'
  }
}

function applyFilters() {
  Object.assign(activeFilters, cloneFilters(filterForm))
  currentPage.value = 1
  savePreferences()
  syncUrl()
  loadSnapshot({ resetPage: true }).finally(() => {
    if (liveUpdates.value) {
      restartLiveStream()
    }
  })
}

function resetControls() {
  Object.assign(filterForm, cloneFilters(DEFAULT_FILTERS))
  Object.assign(activeFilters, cloneFilters(DEFAULT_FILTERS))
  Object.assign(visibleColumns, { ...DEFAULT_VISIBLE_COLUMNS })
  pageSize.value = '25'
  liveUpdates.value = false
  panelOpen.value = false
  sortBy.value = 'time'
  sortDir.value = 'desc'
  currentPage.value = 1
  savePreferences()
  syncUrl()
  disconnectLiveStream()
  loadSnapshot({ resetPage: true })
}

function refreshNow() {
  savePreferences()
  loadSnapshot({ resetPage: false })
}

function changePage(page) {
  const nextPage = Number(page || 1)
  if (!Number.isFinite(nextPage) || nextPage < 1 || nextPage === currentPage.value || nextPage > lastPage.value) {
    return
  }
  currentPage.value = nextPage
  syncUrl()
  loadSnapshot({ resetPage: false, silent: true })
}

function toggleSort(field) {
  const next = nextSortState(sortBy.value, sortDir.value, field)
  sortBy.value = next.field
  sortDir.value = next.dir
  currentPage.value = 1
  savePreferences()
  syncUrl()
  loadSnapshot({ resetPage: true }).finally(() => {
    if (liveUpdates.value) {
      restartLiveStream()
    }
  })
}

function openIP(ip) {
  window.location.href = buildIPDetailsHref(ip, {
    filters: activeFilters,
    pageSize: pageSize.value,
    page: currentPage.value,
    sortBy: sortBy.value,
    sortDir: sortDir.value,
    liveUpdates: liveUpdates.value,
  })
}

async function runAction({ ip, action, prompt }) {
  const reason = window.prompt(prompt, '')
  if (reason === null) {
    return
  }
  const response = await fetch(`/api/ips/${encodeURIComponent(ip)}/${action}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
    },
    body: JSON.stringify({ actor: 'web-ui', reason }),
  })
  const payload = await response.json().catch(() => ({}))
  if (!response.ok) {
    window.alert(payload.error || `Unable to ${action} ${ip}`)
    return
  }
  await loadSnapshot({ resetPage: false, silent: true })
}

function onColumnsChange() {
  savePreferences()
}

function onPageSizeChange() {
  currentPage.value = 1
  savePreferences()
  syncUrl()
  loadSnapshot({ resetPage: true, silent: true }).finally(() => {
    if (liveUpdates.value) {
      restartLiveStream()
    }
  })
}

function onLiveUpdatesChange() {
  savePreferences()
  if (liveUpdates.value) {
    restartLiveStream()
  } else {
    disconnectLiveStream()
    statusMessage.value = ''
  }
  syncUrl()
}

function onPanelToggle(event) {
  panelOpen.value = event.target.open
  savePreferences()
}

onMounted(() => {
  loadSnapshot({ resetPage: false }).finally(() => {
    if (liveUpdates.value) {
      restartLiveStream()
    }
  })
})

onBeforeUnmount(() => {
  disconnectLiveStream()
})
</script>

<template>
  <div class="requests-log-view">
    <details id="options-panel" class="panel controls-panel" :open="panelOpen" @toggle="onPanelToggle">
      <summary>Filters, pagination, and columns</summary>
      <div class="controls-body">
        <div class="controls-help muted">Use multi-select lists to combine values within the same filter.</div>
        <div class="filters-grid">
          <div class="field">
            <label for="source-filter">Source</label>
            <select id="source-filter" v-model="filterForm.source" multiple size="6">
              <option v-for="source in sources" :key="source" :value="source">{{ source }}</option>
            </select>
            <div class="field-hint">Leave empty for all sources.</div>
          </div>
          <div class="field">
            <label for="method-filter">Method</label>
            <select id="method-filter" v-model="filterForm.method" multiple size="8">
              <option v-for="method in METHOD_OPTIONS" :key="method" :value="method">{{ method }}</option>
            </select>
            <div class="field-hint">Leave empty for any method.</div>
          </div>
          <div class="field">
            <label for="status-filter">HTTP status</label>
            <select id="status-filter" v-model="filterForm.status" multiple size="12">
              <optgroup v-for="group in STATUS_OPTIONS" :key="group.label" :label="group.label">
                <option v-for="option in group.options" :key="option" :value="option">{{ option }}</option>
              </optgroup>
            </select>
            <div class="field-hint">Leave empty for any status.</div>
          </div>
          <div class="field">
            <label for="spamhaus-filter">Spamhaus</label>
            <select id="spamhaus-filter" v-model="filterForm.spamhaus" multiple size="3">
              <option v-for="option in SPAMHAUS_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
            <div class="field-hint">Filter by Spamhaus listing state.</div>
          </div>
          <div class="field">
            <label for="state-filter">State</label>
            <select id="state-filter" v-model="filterForm.state" multiple size="4">
              <option v-for="state in STATE_OPTIONS" :key="state" :value="state">{{ state.charAt(0).toUpperCase() + state.slice(1) }}</option>
            </select>
            <div class="field-hint">Leave empty for all states.</div>
          </div>
          <div class="field">
            <label for="bot-filter">Bots</label>
            <select id="bot-filter" v-model="filterForm.bot" multiple size="4">
              <option v-for="option in BOT_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
            <div class="field-hint">Leave empty for all traffic.</div>
          </div>
          <div class="field">
            <label for="user-agent-filter">User-Agent</label>
            <select id="user-agent-filter" v-model="filterForm.userAgent" multiple size="2">
              <option v-for="option in USER_AGENT_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
            <div class="field-hint">Filter requests by User-Agent presence.</div>
          </div>
          <div class="field">
            <label for="page-size">Rows per page</label>
            <select id="page-size" v-model="pageSize" @change="onPageSizeChange">
              <option v-for="size in PAGE_SIZE_OPTIONS" :key="size" :value="size">{{ size }}</option>
            </select>
          </div>
          <div class="field inline-toggle">
            <input id="auto-refresh-toggle" v-model="liveUpdates" type="checkbox" @change="onLiveUpdatesChange">
            <label for="auto-refresh-toggle">Live updates</label>
          </div>
          <div class="field columns-field">
            <label>Columns</label>
            <div class="columns-grid">
              <label class="column-chip"><input id="column-method" v-model="visibleColumns.method" type="checkbox" @change="onColumnsChange">Method</label>
              <label class="column-chip"><input id="column-source" v-model="visibleColumns.source" type="checkbox" @change="onColumnsChange">Source</label>
              <label class="column-chip"><input id="column-user_agent" v-model="visibleColumns.user_agent" type="checkbox" @change="onColumnsChange">User-Agent</label>
              <label class="column-chip"><input id="column-status" v-model="visibleColumns.status" type="checkbox" @change="onColumnsChange">Status</label>
              <label class="column-chip"><input id="column-spamhaus" v-model="visibleColumns.spamhaus" type="checkbox" @change="onColumnsChange">Spamhaus</label>
              <label class="column-chip"><input id="column-state" v-model="visibleColumns.state" type="checkbox" @change="onColumnsChange">State</label>
              <label class="column-chip"><input id="column-reason" v-model="visibleColumns.reason" type="checkbox" @change="onColumnsChange">Reason</label>
              <label class="column-chip"><input id="column-actions" v-model="visibleColumns.actions" type="checkbox" @change="onColumnsChange">Actions</label>
            </div>
          </div>
        </div>
        <div class="panel-actions">
          <button type="button" @click="applyFilters">Apply</button>
          <button type="button" class="secondary" @click="resetControls">Reset</button>
          <div class="spacer"></div>
        </div>
      </div>
    </details>

    <section class="panel table-panel">
      <div class="toolbar">
        <div>
          <h2>Recent requests</h2>
          <div class="muted">Click an IP to open its detail page. Sort by clicking a column header.</div>
        </div>
        <div class="toolbar-actions">
          <button type="button" class="secondary" @click="refreshNow">Refresh now</button>
        </div>
      </div>
      <div v-if="statusMessage" id="table-status" class="muted">{{ statusMessage }}</div>
      <RequestsPager :current-page="currentPage" :last-page="lastPage" :total-items="totalItems" :page-size="pagerPageSize" @change-page="changePage" />
      <RequestsTable
        :items="items"
        :visible-columns="visibleColumns"
        :sort-by="sortBy"
        :sort-dir="sortDir"
        :loading="loading"
        @sort="toggleSort"
        @open-ip="openIP"
        @action="runAction"
      />
      <RequestsPager :current-page="currentPage" :last-page="lastPage" :total-items="totalItems" :page-size="pagerPageSize" @change-page="changePage" />
      <div v-if="loadError" class="muted error-text">{{ loadError }}</div>
    </section>
  </div>
</template>
