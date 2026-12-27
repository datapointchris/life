import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import AddEditHabitModal from '@/components/habits/AddEditHabitModal.vue'
import type { HabitCategory } from '@/api/client'

const health: HabitCategory = { id: 1, name: 'Health', is_current: true }

const NeuSelectStub = {
  name: 'NeuSelect',
  props: ['modelValue', 'options'],
  emits: ['update:modelValue'],
  template: '<div data-testid="habit-category-input">{{ modelValue }}</div>',
}

// Mounted closed, then opened, because the form loads on that transition.
async function mountModal(editData: { id: number; name: string; category_id: number; minutes: number | null } | null = null) {
  const wrapper = mount(AddEditHabitModal, {
    props: { visible: false, categories: [health], editData: editData && { ...editData, items: [] } },
    global: {
      stubs: {
        AddEditModal: {
          template: '<div><slot :handle-close="() => {}" :handle-success="() => {}" /></div>',
          props: ['visible', 'focusRef'],
        },
        NeuSelect: NeuSelectStub,
        ActionButton: true,
      },
    },
  })
  await wrapper.setProps({ visible: true })
  return wrapper
}

describe('AddEditHabitModal', () => {
  it('sends the minutes typed in as a number', async () => {
    const wrapper = await mountModal()
    await wrapper.get('[data-testid="habit-name-input"]').setValue('Meditate')
    wrapper.findComponent(NeuSelectStub).vm.$emit('update:modelValue', 1)
    await wrapper.get('[data-testid="habit-minutes-input"]').setValue('20')
    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('create')?.[0]?.[0]).toEqual({ name: 'Meditate', category_id: 1, minutes: 20 })
  })

  it('an emptied minutes field sends null, so the edit clears them', async () => {
    const wrapper = await mountModal({ id: 5, name: 'Meditate', category_id: 1, minutes: 20 })
    const minutes = wrapper.get<HTMLInputElement>('[data-testid="habit-minutes-input"]')
    expect(minutes.element.value).toBe('20')
    await minutes.setValue('')
    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('update')?.[0]?.slice(0, 2)).toEqual([5, { name: 'Meditate', category_id: 1, minutes: null }])
  })
})
