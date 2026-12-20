import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useAdminStore } from '../admin'
import type { JobRun, RecurringJob } from '@/api/types'

vi.mock('@/api/client', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  },
}))

import { api } from '@/api/client'
const mockApi = vi.mocked(api)

const testSchedulerJobs: RecurringJob[] = [
  {
    kind: 'autotasks',
    schedule: 'daily at 01:00',
    zone: 'America/New_York',
    next_due_at: '2026-12-21T01:00:00-05:00',
    paused: false,
    paused_until: null,
    last_run: null,
  },
  {
    kind: 'autofun',
    schedule: 'daily at 01:00',
    zone: 'America/New_York',
    next_due_at: '2026-12-21T01:00:00-05:00',
    paused: false,
    paused_until: null,
    last_run: null,
  },
]

describe('useAdminStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  describe('fetchSchedulerJobs', () => {
    it('fetches and stores scheduler jobs', async () => {
      mockApi.get.mockResolvedValueOnce({ data: testSchedulerJobs })
      const store = useAdminStore()
      await store.fetchSchedulerJobs()
      expect(store.schedulerJobs).toEqual(testSchedulerJobs)
      expect(store.schedulerJobs).toHaveLength(2)
    })
  })

  describe('pauseJob', () => {
    it('sends when the pause ends and takes the task the API answers with', async () => {
      const store = useAdminStore()
      store.schedulerJobs = [...testSchedulerJobs]
      const until = '2026-12-27T05:00:00.000Z'
      mockApi.post.mockResolvedValueOnce({ data: { ...testSchedulerJobs[1], paused: true, paused_until: until } })

      await store.pauseJob('autofun', until)

      expect(mockApi.post).toHaveBeenCalledWith('/admin/scheduler/jobs/autofun/pause', { until })
      expect(store.schedulerJobs[1]).toMatchObject({ kind: 'autofun', paused: true, paused_until: until })
    })
  })

  describe('runJobNow', () => {
    it('shows the queued run as the latest', async () => {
      const store = useAdminStore()
      store.schedulerJobs = [...testSchedulerJobs]
      const queued: JobRun = {
        id: 7,
        kind: 'autotasks',
        occurrence: null,
        status: 'queued',
        due_at: '2026-12-20T17:00:00Z',
        claimed_at: null,
        finished_at: null,
        failures: 0,
        error: null,
        actor: 'jobs/autotasks',
      }
      mockApi.post.mockResolvedValueOnce({ data: { ...testSchedulerJobs[0], last_run: queued } })

      await store.runJobNow('autotasks')

      expect(mockApi.post).toHaveBeenCalledWith('/admin/scheduler/jobs/autotasks/run', undefined)
      expect(store.schedulerJobs[0].last_run?.status).toBe('queued')
    })
  })

  describe('fetchConfig', () => {
    it('fetches and stores config sections', async () => {
      const sections = [
        { name: '_general', settings: { ENVIRONMENT: 'testing' } },
        { name: 'auth', settings: { edge_secret: '***MASKED***' } },
      ]
      mockApi.get.mockResolvedValueOnce({ data: sections })
      const store = useAdminStore()
      await store.fetchConfig()
      expect(store.config).toEqual(sections)
      expect(store.config).toHaveLength(2)
    })
  })
})
