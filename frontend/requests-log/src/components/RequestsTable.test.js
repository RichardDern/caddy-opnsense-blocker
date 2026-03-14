import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import RequestsTable from './RequestsTable.vue'

describe('RequestsTable', () => {
  it('renders provider-specific bot chips without using the raw backend icon', () => {
    const wrapper = mount(RequestsTable, {
      props: {
        items: [{
          id: 1,
          occurred_at: '2026-03-14T10:00:00Z',
          client_ip: '203.0.113.10',
          method: 'GET',
          source_name: 'main',
          uri: '/wp-login.php',
          user_agent: 'Googlebot/2.1',
          status: 404,
          spamhaus_status: 'listed',
          current_state: 'review',
          decision_reason: 'Suspicious path prefix',
          bot: { name: 'Googlebot', icon: '🤖', provider_id: 'google_official', verified: true },
          actions: { can_block: true, can_unblock: false },
        }],
        visibleColumns: {
          method: true,
          source: true,
          user_agent: true,
          status: true,
          spamhaus: true,
          state: true,
          reason: true,
          actions: true,
        },
        sortBy: 'time',
        sortDir: 'desc',
        loading: false,
      },
    })

    expect(wrapper.find('.bot-chip').exists()).toBe(true)
    expect(wrapper.find('.bot-chip').text()).toBe('G')
    expect(wrapper.find('.spamhaus-pill').text()).toBe('Yes')
    expect(wrapper.find('.ip-link').text()).toBe('203.0.113.10')
  })
})
