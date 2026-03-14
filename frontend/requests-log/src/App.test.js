import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App.vue'

function okResponse(payload) {
  return {
    ok: true,
    json: async () => payload,
  }
}

async function flushAll() {
  await Promise.resolve()
  await new Promise(resolve => setTimeout(resolve, 0))
}

describe('Requests Log app', () => {
  let fetchMock
  let EventSourceMock

  function deferredResponse() {
    let resolve
    const promise = new Promise(r => {
      resolve = r
    })
    return { promise, resolve }
  }

  beforeEach(() => {
    localStorage.clear()
    window.history.replaceState({}, '', '/requests')
    fetchMock = vi.fn(async () => okResponse({ items: [], total_items: 0, page: 1, last_page: 1 }))
    EventSourceMock = vi.fn(function EventSource(url) {
      this.url = url
      this.close = vi.fn()
      this.addEventListener = vi.fn()
    })
    vi.stubGlobal('fetch', fetchMock)
    vi.stubGlobal('EventSource', EventSourceMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('does not reuse the legacy auto-refresh preference key', async () => {
    localStorage.setItem('cob.requests.autoRefresh', 'true')

    const wrapper = mount(App, {
      props: { sources: ['main'] },
    })
    await flushAll()

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(EventSourceMock).not.toHaveBeenCalled()
    expect(wrapper.find('#options-panel').element.open).toBe(false)
  })

  it('always starts with the filters panel collapsed', async () => {
    localStorage.setItem('cob.requests.panelOpen', 'true')

    const wrapper = mount(App, {
      props: { sources: ['main'] },
    })
    await flushAll()

    expect(wrapper.find('#options-panel').element.open).toBe(false)
  })

  it('does not show a loading status line above the table while fetching', async () => {
    const pending = deferredResponse()
    fetchMock = vi.fn(() => pending.promise)
    vi.stubGlobal('fetch', fetchMock)

    const wrapper = mount(App, {
      props: { sources: ['main'] },
    })

    await Promise.resolve()
    expect(wrapper.find('#table-status').exists()).toBe(false)

    pending.resolve(okResponse({ items: [], total_items: 0, page: 1, last_page: 1 }))
    await flushAll()
  })
})
