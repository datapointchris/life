import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useAdminStore } from '../admin'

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

const testSchedulerJobs = [
  {
    id: 'decrease_task_priority_daily',
    name: 'decrease_task_priority',
    trigger: 'cron[day="*", hour="1"]',
    next_run_time: '2026-03-16T01:00:00',
    time_until_next_run: '6 hours',
    is_paused: false,
  },
  {
    id: 'check_and_run_autofun_daily',
    name: 'check_and_run_autofun',
    trigger: 'cron[hour="1"]',
    next_run_time: null,
    time_until_next_run: 'Paused',
    is_paused: true,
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
    it('updates job in list after pausing', async () => {
      const store = useAdminStore()
      store.schedulerJobs = [...testSchedulerJobs]

      const pausedJob = { ...testSchedulerJobs[0], is_paused: true, next_run_time: null, time_until_next_run: 'Paused' }
      mockApi.post.mockResolvedValueOnce({ data: pausedJob })

      await store.pauseJob('decrease_task_priority_daily')
      expect(store.schedulerJobs[0].is_paused).toBe(true)
    })
  })

  describe('resumeJob', () => {
    it('updates job in list after resuming', async () => {
      const store = useAdminStore()
      store.schedulerJobs = [...testSchedulerJobs]

      const resumedJob = {
        ...testSchedulerJobs[1],
        is_paused: false,
        next_run_time: '2026-03-15T12:00:15',
        time_until_next_run: '15 seconds',
      }
      mockApi.post.mockResolvedValueOnce({ data: resumedJob })

      await store.resumeJob('check_and_run_autofun_daily')
      expect(store.schedulerJobs[1].is_paused).toBe(false)
    })
  })

  describe('deleteJob', () => {
    it('removes job from list', async () => {
      const store = useAdminStore()
      store.schedulerJobs = [...testSchedulerJobs]
      mockApi.delete.mockResolvedValueOnce({})

      await store.deleteJob('check_and_run_autofun_daily')
      expect(store.schedulerJobs).toHaveLength(1)
      expect(store.schedulerJobs[0].id).toBe('decrease_task_priority_daily')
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
