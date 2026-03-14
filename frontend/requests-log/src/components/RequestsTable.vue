<script setup>
import { botChipClasses, botChipTitle, botChipVisual, formatDate, methodClass, spamhausClass, spamhausLabel, statusCodeClass } from '../lib/requests-log'

const props = defineProps({
  items: { type: Array, required: true },
  visibleColumns: { type: Object, required: true },
  sortBy: { type: String, required: true },
  sortDir: { type: String, required: true },
  loading: { type: Boolean, required: true },
})

const emit = defineEmits(['sort', 'open-ip', 'action'])

function sortIndicator(field) {
  if (props.sortBy !== field) {
    return ''
  }
  return props.sortDir === 'asc' ? ' ↑' : ' ↓'
}

function iconPath(kind) {
  return kind === 'unblock'
    ? 'M7.5 12h9m0 0-3-3m3 3-3 3M6 6.75A2.25 2.25 0 0 1 8.25 4.5h7.5A2.25 2.25 0 0 1 18 6.75v10.5A2.25 2.25 0 0 1 15.75 19.5h-7.5A2.25 2.25 0 0 1 6 17.25V6.75Z'
    : 'M12 6v12m6-6H6M6 6.75A2.25 2.25 0 0 1 8.25 4.5h7.5A2.25 2.25 0 0 1 18 6.75v10.5A2.25 2.25 0 0 1 15.75 19.5h-7.5A2.25 2.25 0 0 1 6 17.25V6.75Z'
}

function emitAction(item) {
  if (item.actions?.can_unblock) {
    emit('action', { ip: item.client_ip, action: 'unblock', prompt: 'Reason for manual unblock' })
    return
  }
  if (item.actions?.can_block) {
    emit('action', { ip: item.client_ip, action: 'block', prompt: 'Reason for manual block' })
  }
}

function visibleColumnCount() {
  let count = 3
  for (const key of ['method', 'source', 'user_agent', 'status', 'spamhaus', 'state', 'reason', 'actions']) {
    if (props.visibleColumns[key] !== false) {
      count += 1
    }
  }
  return count
}
</script>

<template>
  <div class="table-shell">
    <table class="requests-table">
      <thead>
        <tr>
          <th class="col-tight col-time"><button type="button" class="sort-button" @click="emit('sort', 'time')">Time{{ sortIndicator('time') }}</button></th>
          <th class="col-fluid col-ip"><button type="button" class="sort-button" @click="emit('sort', 'ip')">IP{{ sortIndicator('ip') }}</button></th>
          <th v-if="visibleColumns.method !== false" class="col-tight col-method"><button type="button" class="sort-button" @click="emit('sort', 'method')">Method{{ sortIndicator('method') }}</button></th>
          <th v-if="visibleColumns.source !== false" class="col-tight col-source"><button type="button" class="sort-button" @click="emit('sort', 'source')">Source{{ sortIndicator('source') }}</button></th>
          <th class="col-fluid col-request"><button type="button" class="sort-button" @click="emit('sort', 'request')">Request{{ sortIndicator('request') }}</button></th>
          <th v-if="visibleColumns.user_agent !== false" class="col-fluid col-user-agent"><button type="button" class="sort-button" @click="emit('sort', 'user_agent')">User-Agent{{ sortIndicator('user_agent') }}</button></th>
          <th v-if="visibleColumns.status !== false" class="col-tight col-status col-center"><button type="button" class="sort-button" @click="emit('sort', 'status')">Status{{ sortIndicator('status') }}</button></th>
          <th v-if="visibleColumns.spamhaus !== false" class="col-tight col-spamhaus col-center"><button type="button" class="sort-button" @click="emit('sort', 'spamhaus')">Spamhaus{{ sortIndicator('spamhaus') }}</button></th>
          <th v-if="visibleColumns.state !== false" class="col-tight col-state"><button type="button" class="sort-button" @click="emit('sort', 'state')">State{{ sortIndicator('state') }}</button></th>
          <th v-if="visibleColumns.reason !== false" class="col-fluid col-reason"><button type="button" class="sort-button" @click="emit('sort', 'reason')">Reason{{ sortIndicator('reason') }}</button></th>
          <th v-if="visibleColumns.actions !== false" class="col-actions">Actions</th>
        </tr>
      </thead>
      <tbody v-if="items.length > 0">
        <tr v-for="item in items" :key="item.id">
          <td class="col-tight col-time mono">{{ formatDate(item.occurred_at) }}</td>
          <td class="col-fluid col-ip mono">
            <div class="ip-cell">
              <span v-if="item.bot" :class="botChipClasses(item.bot)" :title="botChipTitle(item.bot)">{{ botChipVisual(item.bot).short }}</span>
              <a class="ip-link" href="#" :title="item.client_ip || '—'" @click.prevent="emit('open-ip', item.client_ip)">{{ item.client_ip || '—' }}</a>
            </div>
          </td>
          <td v-if="visibleColumns.method !== false" class="col-tight col-method"><span :class="['method-pill', methodClass(item.method)]">{{ (item.method || 'OTHER').toUpperCase() }}</span></td>
          <td v-if="visibleColumns.source !== false" class="col-tight col-source"><span :title="item.source_name || '—'">{{ item.source_name || '—' }}</span></td>
          <td class="col-fluid col-request mono"><span class="ellipsis" :title="item.uri || '—'">{{ item.uri || '—' }}</span></td>
          <td v-if="visibleColumns.user_agent !== false" class="col-fluid col-user-agent"><span class="ellipsis" :title="item.user_agent || '—'">{{ item.user_agent || '—' }}</span></td>
          <td v-if="visibleColumns.status !== false" class="col-tight col-status col-center"><span :class="['status-code', statusCodeClass(item.status)]">{{ item.status || 0 }}</span></td>
          <td v-if="visibleColumns.spamhaus !== false" class="col-tight col-spamhaus col-center"><span :class="['spamhaus-pill', spamhausClass(item.spamhaus_status)]">{{ spamhausLabel(item.spamhaus_status) }}</span></td>
          <td v-if="visibleColumns.state !== false" class="col-tight col-state"><span :class="['state-pill', item.current_state || 'observed']">{{ item.current_state || 'observed' }}</span></td>
          <td v-if="visibleColumns.reason !== false" class="col-fluid col-reason"><span class="ellipsis" :title="item.decision_reason || '—'">{{ item.decision_reason || '—' }}</span></td>
          <td v-if="visibleColumns.actions !== false" class="col-actions">
            <button
              v-if="item.actions?.can_block || item.actions?.can_unblock"
              type="button"
              :class="['action-icon', item.actions?.can_unblock ? 'unblock' : 'block']"
              :title="item.actions?.can_unblock ? 'Unblock this IP' : 'Block this IP'"
              :aria-label="item.actions?.can_unblock ? 'Unblock this IP' : 'Block this IP'"
              @click="emitAction(item)"
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path :d="iconPath(item.actions?.can_unblock ? 'unblock' : 'block')" />
              </svg>
            </button>
          </td>
        </tr>
      </tbody>
      <tbody v-else>
        <tr>
          <td :colspan="visibleColumnCount()" class="empty-row">
            {{ loading ? 'Loading requests…' : 'No requests match the current filters in the last 24 hours.' }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
