import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createTestingPinia } from '@pinia/testing'
import AdminSchedulerView from '../AdminSchedulerView.vue'
import AdminConfigView from '../AdminConfigView.vue'
import { useAdminStore } from '@/stores/admin'
import type { SchedulerJob, EnvironmentConfigSection } from '@/api/client'

vi.mock('@/composables/useNotifications', () => ({
  useNotifications: () => ({
    show: vi.fn(),
    close: vi.fn(),
    closeAll: vi.fn(),
    notifications: { value: [] },
  }),
}))

vi.mock('@/composables/formatDate', () => ({
  formatDate: (date: string) => `formatted:${date}`,
}))

const testJobs: SchedulerJob[] = [
  {
    id: 'daily-priorities',
    name: 'Update Task Priorities',
    trigger: 'cron[hour=6, minute=0]',
    next_run_time: '2026-03-30T06:00:00Z',
    time_until_next_run: '18h 0m',
    is_paused: false,
  },
  {
    id: 'weekly-prune',
    name: 'Docker Prune',
    trigger: 'cron[day_of_week=sun, hour=3]',
    next_run_time: null,
    time_until_next_run: 'N/A',
    is_paused: true,
  },
]

const testConfig: EnvironmentConfigSection[] = [
  {
    name: '_general',
    settings: { ENVIRONMENT: 'testing', DEBUG: 'false' },
  },
  {
    name: 'auth',
    settings: { edge_secret: '***MASKED***' },
  },
]

// --- AdminSchedulerView ---

function createSchedulerWrapper(storeState: Record<string, unknown> = {}) {
  return mount(AdminSchedulerView, {
    global: {
      plugins: [
        createTestingPinia({
          initialState: {
            admin: {
              schedulerJobs: [],
              schedulerJobsLoading: false,
              jobHistory: [],
              jobHistoryLoading: false,
              error: null,
              ...storeState,
            },
          },
          stubActions: true,
          createSpy: vi.fn,
        }),
      ],
    },
  })
}

describe('AdminSchedulerView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('calls fetchSchedulerJobs on mount', () => {
    createSchedulerWrapper()
    const store = useAdminStore()
    expect(store.fetchSchedulerJobs).toHaveBeenCalledOnce()
  })

  it('renders loading state', () => {
    const wrapper = createSchedulerWrapper({ schedulerJobsLoading: true })
    expect(wrapper.text()).toContain('Loading...')
  })

  it('renders empty state when no jobs', () => {
    const wrapper = createSchedulerWrapper()
    expect(wrapper.text()).toContain('No scheduler jobs found')
  })

  it('renders job cards with details', () => {
    const wrapper = createSchedulerWrapper({ schedulerJobs: testJobs })
    expect(wrapper.text()).toContain('Update Task Priorities')
    expect(wrapper.text()).toContain('cron[hour=6, minute=0]')
    expect(wrapper.text()).toContain('18h 0m')
    expect(wrapper.text()).toContain('Running')
  })

  it('shows Paused badge for paused jobs', () => {
    const wrapper = createSchedulerWrapper({ schedulerJobs: testJobs })
    expect(wrapper.text()).toContain('Docker Prune')
    expect(wrapper.findAll('.admin-status--warn').some((el) => el.text() === 'Paused')).toBe(true)
  })

  it('shows Resume button for paused jobs and Pause for running', () => {
    const wrapper = createSchedulerWrapper({ schedulerJobs: testJobs })
    const buttons = wrapper.findAll('button')
    const buttonTexts = buttons.map((b) => b.text())
    expect(buttonTexts).toContain('Pause')
    expect(buttonTexts).toContain('Resume')
  })

  it('calls pauseJob when Pause clicked', async () => {
    const wrapper = createSchedulerWrapper({ schedulerJobs: testJobs })
    const store = useAdminStore()

    const pauseBtn = wrapper.findAll('button').find((b) => b.text() === 'Pause')!
    await pauseBtn.trigger('click')

    expect(store.pauseJob).toHaveBeenCalledWith('daily-priorities')
  })
})

// --- AdminConfigView ---

function createConfigWrapper(storeState: Record<string, unknown> = {}) {
  return mount(AdminConfigView, {
    global: {
      plugins: [
        createTestingPinia({
          initialState: {
            admin: {
              config: [],
              configLoading: false,
              error: null,
              ...storeState,
            },
          },
          stubActions: true,
          createSpy: vi.fn,
        }),
      ],
    },
  })
}

describe('AdminConfigView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('calls fetchConfig on mount', () => {
    createConfigWrapper()
    const store = useAdminStore()
    expect(store.fetchConfig).toHaveBeenCalledOnce()
  })

  it('renders loading state', () => {
    const wrapper = createConfigWrapper({ configLoading: true })
    expect(wrapper.text()).toContain('Loading...')
  })

  it('renders empty state when no config', () => {
    const wrapper = createConfigWrapper()
    expect(wrapper.text()).toContain('No configuration loaded')
  })

  it('renders config sections with setting counts', () => {
    const wrapper = createConfigWrapper({ config: testConfig })
    expect(wrapper.text()).toContain('General')
    expect(wrapper.text()).toContain('2 settings')
    expect(wrapper.text()).toContain('Auth')
  })

  it('renders config key-value pairs', () => {
    const wrapper = createConfigWrapper({ config: testConfig })
    expect(wrapper.text()).toContain('ENVIRONMENT')
    expect(wrapper.text()).toContain('testing')
  })

  it('applies masked class to secret values', () => {
    const wrapper = createConfigWrapper({ config: testConfig })
    const maskedEl = wrapper.find('.config-entry__value--masked')
    expect(maskedEl.exists()).toBe(true)
    expect(maskedEl.text()).toBe('***MASKED***')
  })

  it('formats _general section name as General', () => {
    const wrapper = createConfigWrapper({ config: testConfig })
    const summaries = wrapper.findAll('summary')
    expect(summaries[0]!.text()).toContain('General')
  })
})
