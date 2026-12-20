import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createTestingPinia } from '@pinia/testing'
import AdminSchedulerView from '../AdminSchedulerView.vue'
import AdminConfigView from '../AdminConfigView.vue'
import { useAdminStore } from '@/stores/admin'
import type { RecurringJob, EnvironmentConfigSection } from '@/api/client'
import { dayStart } from '@/composables/calendarDay'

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

const testJobs: RecurringJob[] = [
  {
    kind: 'autotasks',
    schedule: 'daily at 01:00',
    zone: 'America/New_York',
    next_due_at: '2026-12-20T01:00:00-05:00',
    paused: false,
    paused_until: null,
    last_run: {
      id: 3,
      kind: 'autotasks',
      occurrence: 'autotasks@2026-12-19T01:00:00-05:00',
      status: 'done',
      due_at: '2026-12-19T01:00:00-05:00',
      claimed_at: '2026-12-19T06:00:02Z',
      finished_at: '2026-12-19T06:00:03Z',
      failures: 0,
      error: null,
      actor: 'jobs/autotasks',
    },
  },
  {
    kind: 'autofun',
    schedule: 'daily at 01:00',
    zone: 'America/New_York',
    next_due_at: '2026-12-20T01:00:00-05:00',
    paused: true,
    paused_until: '2026-12-27T05:00:00Z',
    last_run: {
      id: 4,
      kind: 'autofun',
      occurrence: 'autofun@2026-12-19T01:00:00-05:00',
      status: 'failed',
      due_at: '2026-12-19T01:00:00-05:00',
      claimed_at: '2026-12-19T06:00:02Z',
      finished_at: '2026-12-19T06:00:03Z',
      failures: 1,
      error: 'ypl unreachable',
      actor: 'jobs/autofun',
    },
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

  it('renders empty state when no jobs', () => {
    const wrapper = createSchedulerWrapper()
    expect(wrapper.text()).toContain('No scheduler jobs found')
  })

  it('shows each task with its next due time, its pause, its last run and the outcome with its error', () => {
    const wrapper = createSchedulerWrapper({ schedulerJobs: testJobs })
    const autofun = wrapper.get('[data-testid="scheduler-job-autofun"]').text()
    expect(autofun).toContain('daily at 01:00')
    expect(autofun).toContain('formatted:2026-12-20T01:00:00-05:00')
    expect(wrapper.get('[data-testid="scheduler-paused-autofun"]').text()).toBe('until formatted:2026-12-27T05:00:00Z')
    expect(autofun).toContain('formatted:2026-12-19T06:00:02Z')
    expect(wrapper.get('[data-testid="scheduler-outcome-autofun"]').text()).toBe('failed: ypl unreachable')
    expect(wrapper.get('[data-testid="scheduler-outcome-autotasks"]').text()).toBe('done')
    expect(wrapper.get('[data-testid="scheduler-zone"]').text()).toContain('America/New_York')
  })

  it('pauses until the start of the picked day, resumes a paused task and runs one now', async () => {
    const wrapper = createSchedulerWrapper({ schedulerJobs: testJobs })
    const store = useAdminStore()

    await wrapper.get('[data-testid="scheduler-pause-until-autotasks"]').setValue('2026-12-27')
    await wrapper.get('[data-testid="scheduler-pause-autotasks"]').trigger('click')
    expect(store.pauseJob).toHaveBeenCalledWith('autotasks', dayStart('2026-12-27'))

    expect(wrapper.find('[data-testid="scheduler-pause-autofun"]').exists()).toBe(false)
    await wrapper.get('[data-testid="scheduler-resume-autofun"]').trigger('click')
    expect(store.resumeJob).toHaveBeenCalledWith('autofun')

    await wrapper.get('[data-testid="scheduler-run-autofun"]').trigger('click')
    expect(store.runJobNow).toHaveBeenCalledWith('autofun')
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
