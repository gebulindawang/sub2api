import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import type { AdminUser } from '@/types'
import Select from '@/components/common/Select.vue'
import UserEditModal from '../UserEditModal.vue'

const { update, updateUserAttributeValues, listUserTeams, showSuccess, showError } = vi.hoisted(() => ({
  update: vi.fn(),
  updateUserAttributeValues: vi.fn(),
  listUserTeams: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    users: { update },
    userAttributes: { updateUserAttributeValues },
    teams: { listUserTeams }
  }
}))

const auth = vi.hoisted(() => ({ user: { id: 1, role: 'admin' }, isDelegatedAdmin: false }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError })
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard: vi.fn() })
}))

// useStepUp pulls in the API client, which needs the real i18n instance.
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key
  })
}))

const mountModal = (concurrency: number, role: AdminUser['role'] = 'user', id = 7) => mount(UserEditModal, {
  props: {
    show: true,
    user: { id, email: 'user@example.test', username: 'user', notes: '', role, concurrency, rpm_limit: 0 } as AdminUser
  },
  global: {
    stubs: {
      BaseDialog: {
        props: ['show', 'title'],
        template: '<div v-if="show"><slot /><slot name="footer" /></div>'
      },
      Select: true,
      Icon: true,
      UserAttributeForm: true,
      TotpStepUpDialog: true
    }
  }
})

describe('UserEditModal concurrency', () => {
  beforeEach(() => {
    auth.user.id = 1
    auth.isDelegatedAdmin = false
    update.mockReset()
    updateUserAttributeValues.mockReset()
    listUserTeams.mockReset()
    showSuccess.mockReset()
    showError.mockReset()
    update.mockResolvedValue({})
    listUserTeams.mockResolvedValue([])
  })

  // Regression coverage for issue #5977: the gateway treats concurrency <= 0 as
  // unlimited (AcquireUserSlot) and both the batch limits endpoint and the bulk
  // edit modal accept 0, so this dialog must not be the only place that rejects
  // it — doing so blocked every other edit on such a user.
  it('saves an unlimited (0) concurrency instead of blocking the whole form', async () => {
    const wrapper = mountModal(0)

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(showError).not.toHaveBeenCalled()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ concurrency: 0 }))
    expect(wrapper.emitted('success')).toBeTruthy()
  })

  it('lets the primary administrator assign either administrative role', async () => {
    const wrapper = mountModal(1, 'observer')
    const select = wrapper.getComponent(Select)
    expect(select.props('modelValue')).toBe('observer')
    expect(select.props('options').map(option => option.value)).toEqual(['user', 'admin', 'observer'])
    expect(select.props('disabled')).toBe(false)
    select.vm.$emit('update:modelValue', 'admin')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ role: 'admin' }))
  })

  it('keeps the primary role fixed and omits roles for delegated edits', async () => {
    const primary = mountModal(1, 'admin', 1)
    expect(primary.getComponent(Select).props('disabled')).toBe(true)
    primary.unmount()
    auth.user.id = 8
    auth.isDelegatedAdmin = true
    const wrapper = mountModal(1)
    expect(wrapper.getComponent(Select).props('disabled')).toBe(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ username: 'user', notes: '', concurrency: 1 }))
    expect(update.mock.calls[0][1]).not.toHaveProperty('role')
  })

  it('still rejects a negative concurrency', async () => {
    const wrapper = mountModal(3)

    await wrapper.get('[data-test="concurrency-input"]').setValue('-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('admin.users.concurrencyNonNegative')
    expect(update).not.toHaveBeenCalled()
  })

  it('does not request teams or submit restricted profile fields for an administrator', async () => {
    auth.user.id = 8
    auth.isDelegatedAdmin = true
    const wrapper = mountModal(1, 'admin')

    await flushPromises()
    expect(listUserTeams).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="user-edit-teams"]').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(update).toHaveBeenCalledWith(7, { username: 'user', notes: '' })
  })
})
