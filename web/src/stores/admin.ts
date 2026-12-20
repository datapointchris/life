import { ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import { ApiError } from '@/api/errors'
import { createLogger } from '@/utils/logger'
import type { SchedulerJob, SchedulerJobRun, EnvironmentConfigSection } from '@/api/client'

const logger = createLogger('AdminStore')

export const useAdminStore = defineStore('admin', () => {
  const error = ref<ApiError | null>(null)

  // Scheduler
  const schedulerJobs = ref<SchedulerJob[]>([])
  const schedulerJobsLoading = ref(false)
  const jobHistory = ref<SchedulerJobRun[]>([])
  const jobHistoryLoading = ref(false)

  // Config
  const config = ref<EnvironmentConfigSection[]>([])
  const configLoading = ref(false)

  // --- Scheduler ---

  async function fetchSchedulerJobs() {
    schedulerJobsLoading.value = true
    error.value = null
    try {
      const response = await api.get('/admin/scheduler/jobs')
      schedulerJobs.value = response.data
      logger.info('scheduler_jobs_fetched', { count: schedulerJobs.value.length })
    } catch (e) {
      error.value =
        e instanceof ApiError
          ? e
          : new ApiError({ message: 'Failed to fetch scheduler jobs', detail: 'Failed to fetch scheduler jobs', status: 500 })
      logger.error('scheduler_jobs_fetch_failed', { error: error.value.detail })
    } finally {
      schedulerJobsLoading.value = false
    }
  }

  async function pauseJob(jobId: string) {
    try {
      const response = await api.post(`/admin/scheduler/jobs/${jobId}/pause`)
      const idx = schedulerJobs.value.findIndex((j) => j.id === jobId)
      if (idx !== -1) schedulerJobs.value[idx] = response.data
      logger.info('scheduler_job_paused', { job_id: jobId })
    } catch (e) {
      error.value = e instanceof ApiError ? e : new ApiError({ message: 'Failed to pause job', detail: 'Failed to pause job', status: 500 })
      logger.error('scheduler_job_pause_failed', { job_id: jobId, error: error.value.detail })
      throw e
    }
  }

  async function resumeJob(jobId: string) {
    try {
      const response = await api.post(`/admin/scheduler/jobs/${jobId}/resume`)
      const idx = schedulerJobs.value.findIndex((j) => j.id === jobId)
      if (idx !== -1) schedulerJobs.value[idx] = response.data
      logger.info('scheduler_job_resumed', { job_id: jobId })
    } catch (e) {
      error.value =
        e instanceof ApiError ? e : new ApiError({ message: 'Failed to resume job', detail: 'Failed to resume job', status: 500 })
      logger.error('scheduler_job_resume_failed', { job_id: jobId, error: error.value.detail })
      throw e
    }
  }

  async function deleteJob(jobId: string) {
    try {
      await api.delete(`/admin/scheduler/jobs/${jobId}`)
      schedulerJobs.value = schedulerJobs.value.filter((j) => j.id !== jobId)
      logger.info('scheduler_job_deleted', { job_id: jobId })
    } catch (e) {
      error.value =
        e instanceof ApiError ? e : new ApiError({ message: 'Failed to delete job', detail: 'Failed to delete job', status: 500 })
      logger.error('scheduler_job_delete_failed', { job_id: jobId, error: error.value.detail })
      throw e
    }
  }

  async function fetchJobHistory(jobId?: string) {
    jobHistoryLoading.value = true
    try {
      const params = jobId ? { job_id: jobId } : {}
      const response = await api.get('/admin/scheduler/history', { params })
      jobHistory.value = response.data
      logger.info('job_history_fetched', { count: jobHistory.value.length, job_id: jobId })
    } catch (e) {
      logger.error('job_history_fetch_failed', { error: e instanceof ApiError ? e.detail : String(e) })
    } finally {
      jobHistoryLoading.value = false
    }
  }

  // --- Config ---

  async function fetchConfig() {
    configLoading.value = true
    error.value = null
    try {
      const response = await api.get('/admin/config')
      config.value = response.data
      logger.info('config_fetched', { sections: config.value.length })
    } catch (e) {
      error.value =
        e instanceof ApiError ? e : new ApiError({ message: 'Failed to fetch config', detail: 'Failed to fetch config', status: 500 })
      logger.error('config_fetch_failed', { error: error.value.detail })
    } finally {
      configLoading.value = false
    }
  }

  return {
    error,
    schedulerJobs,
    schedulerJobsLoading,
    jobHistory,
    jobHistoryLoading,
    config,
    configLoading,
    fetchSchedulerJobs,
    pauseJob,
    resumeJob,
    deleteJob,
    fetchJobHistory,
    fetchConfig,
  }
})
