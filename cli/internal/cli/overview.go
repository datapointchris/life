package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

const (
	// defaultOverviewLimit caps each section so the payload stays a glance. Every
	// capped section reports its pre-cap total, so a capped list never lies about size.
	defaultOverviewLimit = 10

	// printListCap bounds the human view only, independently of the JSON caps.
	printListCap = 5

	// overviewTimeout bounds the read, in place of the longer deadline the API
	// client gives a request that carries none. A dashboard waits on this command.
	overviewTimeout = 15 * time.Second
)

func newOverviewCommand() *cobra.Command {
	var (
		asJSON bool
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "overview",
		Short: "Show everything outstanding right now across the apps",
		Long: "A cross-cutting snapshot: open tasks, habits still due today, the books and\n" +
			"articles you are reading and what is next in each, and approaching countdowns\n" +
			"and events. The API composes it in one read, so a dashboard needs a single call.",
		Example: "  life overview\n  life overview --json\n  life overview --limit 3",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), overviewTimeout)
			defer cancel()

			overview, err := client.GetOverview(ctx, limit, LocalZoneName())
			var apiErr *api.APIError
			if errors.As(err, &apiErr) && apiErr.NotFound() {
				return errors.New("the API serves no overview, so it is older than this CLI — update the API, or install the previous CLI")
			}
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), overview)
			}
			printOverview(cmd.OutOrStdout(), cmd.ErrOrStderr(), overview)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the overview as JSON to stdout")
	addCapFlag(cmd, &limit, defaultOverviewLimit, "Maximum number of items to show per section, the habit board aside")
	return cmd
}

// printOverview renders the overview for a human. Warnings go to errOut, not
// out: a degraded section is a diagnostic about the read, and mixing it into the
// snapshot corrupts the stream for anything reading the plain output. In --json
// mode they stay in the payload, where they are part of the schema.
func printOverview(out, errOut io.Writer, r api.Overview) {
	printTaskSection(out, r.Tasks)
	printHabitSection(out, r.Habits)
	printBookSection(out, r.Books)
	printArticleSection(out, r.Articles)
	printUpcomingSection(out, r.Countdowns, r.Events, r.GeneratedAt)

	for _, warning := range r.Warnings {
		_, _ = fmt.Fprintf(errOut, "warning: %s: %s\n", warning.Section, warning.Message)
	}
}

func printTaskSection(out io.Writer, section api.TaskSection) {
	_, _ = fmt.Fprintf(out, "Tasks (%d open)\n", section.Total)
	if len(section.Items) == 0 {
		_, _ = fmt.Fprintln(out, "  (none)")
		return
	}
	tasks := section.Items[:min(len(section.Items), printListCap)]
	numbers := make([]string, len(tasks))
	categories := make([]string, len(tasks))
	for i, task := range tasks {
		numbers[i] = fmt.Sprintf("  %d", i+1)
		categories[i] = task.Category
	}
	nameWidth := max(listWidth()-cellWidth(numbers...)-cellWidth(categories...)-2*columnGap, minFreeTextWidth)

	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	for i, task := range tasks {
		writeRow(tw, []string{numbers[i]}, wrapCell(task.Name, nameWidth), []string{task.Category})
	}
	_ = tw.Flush()
}

func printHabitSection(out io.Writer, section api.HabitSection) {
	_, _ = fmt.Fprintf(out, "\nHabits (%d of %d done today)\n", len(section.CompletedToday), section.CurrentTotal)
	if len(section.DueToday) == 0 {
		_, _ = fmt.Fprintln(out, "  (all done)")
		return
	}
	names := make([]string, 0, len(section.DueToday))
	for _, habit := range section.DueToday {
		names = append(names, habit.Name)
	}
	_, _ = fmt.Fprintf(out, "  due: %s\n", strings.Join(names, ", "))
}

func printBookSection(out io.Writer, section api.BookSection) {
	_, _ = fmt.Fprintf(out, "\nBooks (%d reading, %d queued)\n", len(section.Reading), section.NextUpTotal)
	if len(section.Reading) == 0 && len(section.NextUp) == 0 {
		_, _ = fmt.Fprintln(out, "  (none)")
		return
	}
	books := slices.Concat(section.Reading, section.NextUp[:min(len(section.NextUp), printListCap)])
	labels := make([]string, len(books))
	authorWidth := 0
	for i, book := range books {
		labels[i] = "  next:"
		if i < len(section.Reading) {
			labels[i] = "  reading:"
		}
		authorWidth = max(authorWidth, cellWidth(strings.Join(strings.Fields(book.Author), " ")))
	}
	// TITLE and AUTHOR share the free columns as a books list row does.
	authorWidth = min(authorWidth, bookAuthorWidth)
	titleWidth := max(listWidth()-cellWidth(labels...)-2*columnGap-authorWidth, minFreeTextWidth)

	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	for i, book := range books {
		writeRow(tw, []string{labels[i]}, wrapCell(book.Title, titleWidth), wrapCell(book.Author, authorWidth))
	}
	_ = tw.Flush()
}

// articleReadSummary is the clause that says whether the pile is moving. Empty
// when nothing has ever been read: "0 read" beside a list nobody has touched adds
// no fact the unread count did not already carry.
func articleReadSummary(section api.ArticleSection) string {
	if section.LastReadAt == nil {
		return ""
	}
	return fmt.Sprintf(", %d read in 30d, last %s",
		section.ReadLast30Days, localDay(*section.LastReadAt))
}

func printArticleSection(out io.Writer, section api.ArticleSection) {
	_, _ = fmt.Fprintf(out, "\nArticles (%d unread%s)\n", section.UnreadTotal, articleReadSummary(section))
	if section.Current == nil && len(section.Unread) == 0 {
		_, _ = fmt.Fprintln(out, "  (none)")
		return
	}
	var labels, titles []string
	if section.Current != nil {
		labels, titles = append(labels, "  reading:"), append(titles, section.Current.Title)
	}
	for _, article := range section.Unread[:min(len(section.Unread), printListCap)] {
		labels, titles = append(labels, "  next:"), append(titles, article.Title)
	}
	titleWidth := max(listWidth()-cellWidth(labels...)-columnGap, minFreeTextWidth)

	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	for i, title := range titles {
		writeRow(tw, []string{labels[i]}, wrapCell(title, titleWidth))
	}
	_ = tw.Flush()
}

// printUpcomingSection interleaves countdowns and events chronologically. They
// stay separate in the JSON — a consumer may want one without the other — but
// what is coming up next is a single question, so the human view merges them.
func printUpcomingSection(out io.Writer, countdowns api.CountdownSection, events api.EventSection, now time.Time) {
	_, _ = fmt.Fprintln(out, "\nUpcoming")
	if countdowns.Total == 0 && events.Total == 0 {
		_, _ = fmt.Fprintln(out, "  (none)")
		return
	}

	entries := make([]upcomingEntry, 0, len(countdowns.Items)+len(events.Items))
	for _, countdown := range countdowns.Items {
		entries = append(entries, upcomingEntry{countdown.DueDate, countdown.Name, "countdown"})
	}
	for _, event := range events.Items {
		date := api.EventInstant(event).In(now.Location()).Format("2006-01-02")
		entries = append(entries, upcomingEntry{date, event.Name, "event"})
	}
	sort.SliceStable(entries, func(a, b int) bool { return entries[a].date < entries[b].date })

	entries = entries[:min(len(entries), printListCap)]
	dates := make([]string, len(entries))
	kinds := make([]string, len(entries))
	for i, entry := range entries {
		dates[i] = "  " + entry.date
		kinds[i] = entry.kind
	}
	nameWidth := max(listWidth()-cellWidth(dates...)-cellWidth(kinds...)-2*columnGap, minFreeTextWidth)

	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	for i, entry := range entries {
		writeRow(tw, []string{dates[i]}, wrapCell(entry.name, nameWidth), []string{entry.kind})
	}
	_ = tw.Flush()
}

type upcomingEntry struct {
	date string
	name string
	kind string
}
