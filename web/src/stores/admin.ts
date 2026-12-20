import { ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import { ApiError } from '@/api/errors'
import { createLogger } from '@/utils/logger'
import type { RecurringJob, JobRun, EnvironmentConfigSection } from '@/api/client'

const logger = createLogger('AdminStore')

export const useAdminStore = defineStore('admin', () => {
  const error = ref<ApiError | null>(null)

  // Scheduler: the job queue's recurring tasks
  const schedulerJobs = ref<RecurringJob[]>([])
  const schedulerJobsLoading = ref(false)
  const jobHistory = ref<JobRun[]>([])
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

  function replaceJob(job: RecurringJob) {
    const idx = schedulerJobs.value.findIndex((j) => j.kind === job.kind)
    if (idx === -1) schedulerJobs.value.push(job)
    else schedulerJobs.value[idx] = job
  }

  /** Ask the queue to act on one recurring task, and take the task's state it answers with. */
  async function actOnJob(kind: string, action: 'pause' | 'resume' | 'run', body?: { until: string | null }) {
    try {
      const response = await api.post(`/admin/scheduler/jobs/${kind}/${action}`, body)
      replaceJob(response.data)
      logger.info(`scheduler_job_${action}`, { kind, until: body?.until })
    } catch (e) {
      error.value =
        e instanceof ApiError
          ? e
          : new ApiError({ message: `Failed to ${action} ${kind}`, detail: `Failed to ${action} ${kind}`, status: 500 })
      logger.error(`scheduler_job_${action}_failed`, { kind, error: error.value.detail })
      throw e
    }
  }

  /** Pause a recurring task until `until`, an instant, or until it is resumed. */
  async function pauseJob(kind: string, until: string | null = null) {
    await actOnJob(kind, 'pause', { until })
  }

  async function resumeJob(kind: string) {
    await actOnJob(kind, 'resume')
  }

  async function runJobNow(kind: string) {
    await actOnJob(kind, 'run')
  }

  async function fetchJobHistory(kind?: string) {
    jobHistoryLoading.value = true
    try {
      const params = kind ? { kind } : {}
      const response = await api.get('/admin/scheduler/history', { params })
      jobHistory.value = response.data
      logger.info('job_history_fetched', { count: jobHistory.value.length, kind })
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
    runJobNow,
    fetchJobHistory,
    fetchConfig,
  }
})
