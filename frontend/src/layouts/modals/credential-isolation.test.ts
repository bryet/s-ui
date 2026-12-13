import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import QrCode from './QrCode.vue'
import ClientModal from './Client.vue'

const api = vi.hoisted(() => ({ loadClients: vi.fn(), loadInbounds: vi.fn() }))
vi.mock('@/store/modules/data', () => ({ default: () => ({ ...api, subURI: 'https://example.test/sub/' }) }))
vi.mock('notivue', () => ({ push: { success: vi.fn(), error: vi.fn() } }))

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(done => { resolve = done })
  return { promise, resolve }
}
const global = { mocks: { $t: (key: string) => key } }

describe('credential modal load isolation', () => {
  beforeEach(() => { api.loadClients.mockReset(); api.loadInbounds.mockReset() })
  it('does not fetch all inbounds for an unbound client', async () => {
    api.loadClients.mockResolvedValue({ name: 'alice', inbounds: [], config: { l2tp: { password: 'saved' } } })
    const wrapper = shallowMount(QrCode, { props: { id: 1, visible: false }, global })
    await wrapper.setProps({ visible: true })
    await flushPromises()
    expect(api.loadInbounds).not.toHaveBeenCalled()
    wrapper.unmount()
  })
  it('discards bound-inbound credentials when closed before the response', async () => {
    const late = deferred<unknown[]>()
    api.loadClients.mockResolvedValue({ name: 'alice', inbounds: [1], config: { l2tp: { password: 'saved' } } })
    api.loadInbounds.mockReturnValue(late.promise)
    const wrapper = shallowMount(QrCode, { props: { id: 1, visible: false }, global })
    await wrapper.setProps({ visible: true })
    await flushPromises()
    expect(api.loadInbounds).toHaveBeenCalledWith([1])
    await wrapper.setProps({ visible: false })
    late.resolve([{ id: 1, type: 'l2tp', psk: 'secret' }])
    await flushPromises()
    expect(wrapper.vm.$data.client).toEqual({})
    expect(wrapper.vm.$data.boundInbounds).toEqual([])
    wrapper.unmount()
  })
  it('cannot overwrite the new client with the previous client response', async () => {
    const old = deferred<unknown>()
    api.loadClients.mockReturnValueOnce(old.promise).mockResolvedValueOnce({ name: 'bob', inbounds: [], config: {} })
    const wrapper = shallowMount(ClientModal, { props: { id: 1, visible: false, inboundTags: [], groups: [] }, global })
    await wrapper.setProps({ visible: true })
    await wrapper.setProps({ id: 2 })
    await flushPromises()
    old.resolve({ name: 'alice', inbounds: [1], config: { l2tp: { password: 'old-secret' } } })
    await flushPromises()
    expect(wrapper.vm.$data.client.name).toBe('bob')
    expect(api.loadInbounds).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
