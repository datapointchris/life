package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/goclikit/timewindow"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

func newSchedulerCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "scheduler",
		Short: "See and steer the jobs that life runs on a schedule",
		Long: "The recurring jobs, such as autotasks and autofun, that life's queue runs on\n" +
			"your calendar: when each is next due, whether it is paused, and how its runs\n" +
			"went. A job is named by its kind, as list prints it.",
		Example: "  life scheduler list                     every job and when it is next due\n" +
			"  life scheduler runs --kind autotasks    how the last autotasks runs went\n" +
			"  life scheduler run autofun              queue one autofun run now",
	})
	goclikit.WithRecoveryHints(cmd, "List every recurring job: life scheduler list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newSchedulerListCommand(), newSchedulerRunsCommand())...)
	cmd.AddCommand(inGroup(groupChanging,
		newSchedulerPauseCommand(), newSchedulerResumeCommand(), newSchedulerRunCommand(),
	)...)
	return cmd
}

func newSchedulerListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List every recurring job, its next run and its last",
		Example: "  life scheduler list\n  life scheduler list --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			jobs, err := client.ListRecurringJobs(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), jobs)
			}
			printRecurringJobs(cmd.OutOrStdout(), jobs)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the jobs as JSON to stdout")
	return cmd
}

func newSchedulerRunsCommand() *cobra.Command {
	var (
		kind   string
		asJSON bool
		limit  int
	)
	cmd := &cobra.Command{
		Use:     "runs",
		Short:   "List finished runs, done or failed, newest first",
		Example: "  life scheduler runs\n  life scheduler runs --kind autofun --limit 5",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			runs, err := client.ListJobRuns(cmd.Context(), kind, limitFlag(cmd))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), runs)
			}
			printJobRuns(cmd.OutOrStdout(), runs)
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "Only this job's runs, such as autotasks")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the runs as JSON to stdout")
	addServerCappedLimitFlag(cmd, &limit, 50)
	return cmd
}

func newSchedulerPauseCommand() *cobra.Command {
	var (
		until  string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "pause <kind>",
		Short: "Stop a job being queued, until a time or until resumed",
		Long: "With --until the pause ends on its own; a day pauses through the end of it.\n" +
			"Without it the job waits for resume.",
		Example: "  life scheduler pause autofun\n  life scheduler pause autotasks --until 2027-01-03",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var end *time.Time
			if until != "" {
				window, err := timewindow.Parse("", until, time.Now())
				if err != nil {
					return goclikit.UsageError(fmt.Errorf("--until: %w", err))
				}
				end = &window.Until
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			job, err := client.PauseRecurringJob(cmd.Context(), args[0], end)
			if err != nil {
				return handleAPIError(err)
			}
			return reportRecurringJob(cmd, job, asJSON, "Paused")
		},
	}
	cmd.Flags().StringVar(&until, "until", "", "End the pause at this: "+timewindow.Forms)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the job as JSON to stdout")
	return cmd
}

func newSchedulerResumeCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "resume <kind>",
		Short:   "End a pause; a run the pause held back starts at once",
		Example: "  life scheduler resume autofun",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			job, err := client.ResumeRecurringJob(cmd.Context(), args[0])
			if err != nil {
				return handleAPIError(err)
			}
			return reportRecurringJob(cmd, job, asJSON, "Resumed")
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the job as JSON to stdout")
	return cmd
}

func newSchedulerRunCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "run <kind>",
		Short: "Queue one run of a job now, apart from its schedule",
		Long: "The run is queued even while the job is paused, and leaves the schedule as\n" +
			"it was. runs shows how it went once a worker has taken it.",
		Example: "  life scheduler run autotasks",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			job, err := client.RunRecurringJobNow(cmd.Context(), args[0])
			if err != nil {
				return handleAPIError(err)
			}
			return reportRecurringJob(cmd, job, asJSON, "Queued a run of")
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the job as JSON to stdout")
	return cmd
}

func reportRecurringJob(cmd *cobra.Command, job api.RecurringJob, asJSON bool, verb string) error {
	if asJSON {
		return encodeJSON(cmd.OutOrStdout(), job)
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s %s: %s\n", verb, job.Kind, recurringJobState(job))
	return nil
}

func recurringJobState(job api.RecurringJob) string {
	switch {
	case job.Paused && job.PausedUntil != nil:
		return "paused until " + localMinuteOf(*job.PausedUntil)
	case job.Paused:
		return "paused until resumed"
	default:
		return "next due " + localMinuteOf(job.NextDueAt)
	}
}

func printRecurringJobs(out io.Writer, jobs []api.RecurringJob) {
	if len(jobs) == 0 {
		_, _ = fmt.Fprintln(out, "No recurring jobs.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, "KIND\tSCHEDULE\tSTATE\tLAST RUN")
	for _, job := range jobs {
		last := "never"
		if job.LastRun != nil {
			last = jobRunSummary(*job.LastRun)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", job.Kind, scheduleText(job), recurringJobState(job), last)
	}
	_ = tw.Flush()
}

// scheduleText is the schedule as the API words it, in the person's zone. Every
// other time here reads on this machine's clock, so a zone that differs is named.
func scheduleText(job api.RecurringJob) string {
	if job.Zone == "" || job.Zone == LocalZoneName() {
		return job.Schedule
	}
	return job.Schedule + " " + job.Zone
}

func jobRunSummary(run api.JobRun) string {
	at := run.DueAt
	if run.FinishedAt != nil {
		at = *run.FinishedAt
	}
	return run.Status + " " + localMinuteOf(at)
}

func printJobRuns(out io.Writer, runs []api.JobRun) {
	if len(runs) == 0 {
		_, _ = fmt.Fprintln(out, "No finished runs.")
		return
	}
	header := []string{"ID", "KIND", "STATUS", "FINISHED", "FAILURES"}
	rows := make([][]string, len(runs))
	for i, run := range runs {
		finished := "-"
		if run.FinishedAt != nil {
			finished = localMinuteOf(*run.FinishedAt)
		}
		rows[i] = []string{strconv.Itoa(run.ID), run.Kind, run.Status, finished, strconv.Itoa(run.Failures)}
	}
	errorWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tERROR")
	for i, run := range runs {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(strValue(run.Error), errorWidth))...)
	}
	_ = tw.Flush()
}
