import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import RequestsTable from './RequestsTable.vue'

describe('RequestsTable', () => {
  it('does not render bot chips in the requests log IP column', () => {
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
          current_state: 'review',
          decision_reason: 'Suspicious path prefix',
          bot: { name: 'Googlebot', icon: 'G', verified: true },
          actions: { can_block: true, can_unblock: false },
        }],
        visibleColumns: {
          method: true,
          source: true,
          user_agent: true,
          status: true,
          state: true,
          reason: true,
          actions: true,
        },
        sortBy: 'time',
        sortDir: 'desc',
        loading: false,
      },
    })

    expect(wrapper.find('.bot-chip').exists()).toBe(false)
    expect(wrapper.find('.ip-link').text()).toBe('203.0.113.10')
  })
})
