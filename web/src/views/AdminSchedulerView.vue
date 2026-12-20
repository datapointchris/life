<template>
  <div>
    <div
      v-if="store.schedulerJobsLoading"
      class="grid__item"
    >
      <h2>Loading...</h2>
    </div>
    <template v-else>
      <div class="admin-section">
        <h2>
          Scheduler Jobs
          <button
            class="button button--small"
            @click="store.fetchSchedulerJobs()"
          >
            Refresh
          </button>
        </h2>
        <p
          v-if="zone"
          class="scheduler-jobs__zone"
          data-testid="scheduler-zone"
        >
          Each task runs on the {{ zone }} clock.
        </p>
        <div
          v-if="store.schedulerJobs.length === 0"
          class="admin__empty"
        >
          No scheduler jobs found
        </div>
        <table
          v-else
          class="admin-table"
          data-testid="scheduler-jobs"
        >
          <thead>
            <tr>
              <th>Task</th>
              <th>Next due</th>
              <th>Paused</th>
              <th>Last run</th>
              <th>Outcome</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <template
              v-for="job in store.schedulerJobs"
              :key="job.kind"
            >
              <tr :data-testid="`scheduler-job-${job.kind}`">
                <td>
                  <span class="scheduler-job__mono">{{ job.kind }}</span>
                  <div class="scheduler-job__schedule">{{ job.schedule }}</div>
                </td>
                <td>{{ formatDate(job.next_due_at, 'dateTime') }}</td>
                <td>
                  <span
                    :class="job.paused ? 'admin-status admin-status--warn' : 'admin-status admin-status--ok'"
                    :data-testid="`scheduler-paused-${job.kind}`"
                    >{{ pausedText(job) }}</span
                  >
                </td>
                <td>{{ job.last_run ? formatDate(job.last_run.claimed_at ?? job.last_run.due_at, 'dateTime') : 'never' }}</td>
                <td>
                  <span
                    :class="outcomeClass(job.last_run)"
                    :data-testid="`scheduler-outcome-${job.kind}`"
                    >{{ outcomeText(job.last_run) }}</span
                  >
                </td>
                <td class="scheduler-job__actions">
                  <button
                    v-if="job.paused"
                    class="button button--small"
                    :data-testid="`scheduler-resume-${job.kind}`"
                    @click="handleResume(job)"
                  >
                    Resume
                  </button>
                  <template v-else>
                    <input
                      v-model="pauseUntil[job.kind]"
                      type="date"
                      class="textbox"
                      :aria-label="`Pause ${job.kind} until`"
                      :data-testid="`scheduler-pause-until-${job.kind}`"
                    />
                    <button
                      class="button button--small"
                      :data-testid="`scheduler-pause-${job.kind}`"
                      @click="handlePause(job)"
                    >
                      {{ pauseUntil[job.kind] ? 'Pause until…' : 'Pause' }}
                    </button>
                  </template>
                  <button
                    class="button button--small"
                    :data-testid="`scheduler-run-${job.kind}`"
                    @click="handleRunNow(job)"
                  >
                    Run now
                  </button>
                  <button
                    class="button button--small"
                    :data-testid="`scheduler-history-${job.kind}`"
                    @click="toggleHistory(job.kind)"
                  >
                    {{ expandedJob === job.kind ? 'Hide History' : 'History' }}
                  </button>
                </td>
              </tr>
              <tr v-if="expandedJob === job.kind">
                <td colspan="6">
                  <div
                    v-if="store.jobHistoryLoading"
                    class="admin__empty"
                  >
                    Loading history...
                  </div>
                  <div
                    v-else-if="filteredHistory(job.kind).length === 0"
                    class="admin__empty"
                  >
                    No run history
                  </div>
                  <table
                    v-else
                    class="admin-table admin-table--compact"
                  >
                    <thead>
                      <tr>
                        <th>Due</th>
                        <th>Started</th>
                        <th>Took</th>
                        <th>Outcome</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr
                        v-for="run in filteredHistory(job.kind)"
                        :key="run.id"
                      >
                        <td>{{ formatDate(run.due_at, 'dateTime') }}</td>
                        <td>{{ formatDate(run.claimed_at, 'timestamp') }}</td>
                        <td>{{ took(run) }}</td>
                        <td>
                          <span :class="outcomeClass(run)">{{ outcomeText(run) }}</span>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </template>

    <div
      v-if="store.error"
      class="admin-error"
    >
      {{ store.error.userMessage }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useAdminStore } from '@/stores/admin'
import { useNotifications } from '@/composables/useNotifications'
import { ApiError } from '@/api/errors'
import { formatDate } from '@/composables/formatDate'
import { dayStart } from '@/composables/calendarDay'
import type { JobRun, RecurringJob } from '@/api/client'

const store = useAdminStore()
const { show: notify } = useNotifications()
const expandedJob = ref<string | null>(null)
// The day each task's pause would end, as a YYYY-MM-DD key, when one is picked.
const pauseUntil = reactive<Record<string, string>>({})
const zone = computed(() => store.schedulerJobs[0]?.zone ?? null)

onMounted(() => {
  store.fetchSchedulerJobs()
})

function pausedText(job: RecurringJob): string {
  if (!job.paused) return 'no'
  return job.paused_until ? `until ${formatDate(job.paused_until, 'dateTime')}` : 'yes'
}

function outcomeText(run: JobRun | null): string {
  if (!run) return '—'
  return run.status === 'failed' && run.error ? `failed: ${run.error}` : run.status
}

function outcomeClass(run: JobRun | null): string {
  if (!run) return ''
  if (run.status === 'failed') return 'admin-status admin-status--error'
  return run.status === 'done' ? 'admin-status admin-status--ok' : 'admin-status admin-status--warn'
}

function took(run: JobRun): string {
  if (!run.claimed_at || !run.finished_at) return ''
  return `${((Date.parse(run.finished_at) - Date.parse(run.claimed_at)) / 1000).toFixed(2)}s`
}

function filteredHistory(kind: string) {
  return store.jobHistory.filter((r) => r.kind === kind)
}

async function toggleHistory(kind: string) {
  if (expandedJob.value === kind) {
    expandedJob.value = null
    return
  }
  expandedJob.value = kind
  await store.fetchJobHistory(kind)
}

async function act(kind: string, done: string, attempted: string, action: () => Promise<void>) {
  try {
    await action()
    notify(`${done}: ${kind}`, 'success')
  } catch (e) {
    const detail = e instanceof ApiError ? e.userMessage : String(e)
    notify(`Failed to ${attempted} ${kind}: ${detail}`, 'error')
  }
}

async function handlePause(job: RecurringJob) {
  const day = pauseUntil[job.kind]
  await act(job.kind, 'Paused', 'pause', () => store.pauseJob(job.kind, day ? dayStart(day) : null))
  delete pauseUntil[job.kind]
}

async function handleResume(job: RecurringJob) {
  await act(job.kind, 'Resumed', 'resume', () => store.resumeJob(job.kind))
}

async function handleRunNow(job: RecurringJob) {
  await act(job.kind, 'Queued', 'run', () => store.runJobNow(job.kind))
}
</script>

<style scoped>
.scheduler-job__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2xs);
}

.scheduler-job__mono {
  font-family: var(--ff-mono);
}

.scheduler-job__schedule {
  font-size: var(--fs-300);
}
</style>
