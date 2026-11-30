package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

func newCountdownsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "countdowns",
		Short: "List, inspect, and manage your countdowns",
		Long:  "Named future dates and how long is left on each — birthdays, deadlines,\nanniversaries, anything you are counting down to.",
		Example: "  life countdowns list --limit 5  the five due soonest\n" +
			"  life countdowns show 3          one countdown and how long is left",
	})
	goclikit.WithRecoveryHints(cmd, "List every countdown: life countdowns list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newCountdownsListCommand(), newCountdownsShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging, newCountdownsCreateCommand(), newCountdownsEditCommand(), newCountdownsDeleteCommand())...)
	return cmd
}

func newCountdownsListCommand() *cobra.Command {
	var (
		asJSON bool
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all countdowns by due date",
		Long: "Countdowns come back soonest-due first, so --limit takes the ones about to\n" +
			"arrive rather than an arbitrary slice.",
		Example: "  life countdowns list\n  life countdowns list --limit 5\n  life countdowns list --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			countdowns, err := client.ListCountdowns(cmd.Context(), limitFlag(cmd))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), countdowns)
			}
			printCountdownsTable(cmd.OutOrStdout(), countdowns)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output countdowns as JSON to stdout")
	addLimitFlag(cmd, &limit)
	return cmd
}

func newCountdownsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <countdown-id>",
		Short:   "Show a single countdown",
		Example: "  life countdowns show 3",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("countdown id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			countdown, err := client.GetCountdown(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), countdown)
			}
			printCountdownDetail(cmd.OutOrStdout(), countdown)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the countdown as JSON to stdout")
	return cmd
}

func newCountdownsCreateCommand() *cobra.Command {
	var (
		name   string
		due    string
		notes  string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "create --name <name> --due <YYYY-MM-DD> [flags]",
		Short:   "Create a new countdown",
		Example: "  life countdowns create --name \"Lease ends\" --due 2027-03-01",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" {
				return goclikit.UsageError(fmt.Errorf("--name is required"))
			}
			if due == "" {
				return goclikit.UsageError(fmt.Errorf("--due is required (YYYY-MM-DD)"))
			}
			if err := validateDate(due); err != nil {
				return goclikit.UsageError(err)
			}
			in := api.CountdownCreateInput{Name: name, DueDate: due}
			if cmd.Flags().Changed("notes") {
				in.Notes = &notes
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			countdown, err := client.CreateCountdown(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), countdown)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created countdown %q due %s (id %d)\n", countdown.Name, countdown.DueDate, countdown.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Countdown name (required)")
	cmd.Flags().StringVar(&due, "due", "", "Due date, YYYY-MM-DD (required)")
	cmd.Flags().StringVar(&notes, "notes", "", "Markdown notes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created countdown as JSON to stdout")
	return cmd
}

func newCountdownsEditCommand() *cobra.Command {
	var (
		name   string
		due    string
		notes  string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "edit <countdown-id> [flags]",
		Short:   "Change fields on an existing countdown",
		Long:    "Update only the fields whose flags you pass.",
		Example: "  life countdowns edit 3 --due 2027-04-01",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("countdown id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			in := api.CountdownUpdateInput{}
			if f.Changed("name") {
				in.Name = &name
			}
			if f.Changed("notes") {
				in.Notes = &notes
			}
			if f.Changed("due") {
				if err := validateDate(due); err != nil {
					return goclikit.UsageError(err)
				}
				in.DueDate = &due
			}
			if in == (api.CountdownUpdateInput{}) {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one of --name/--due/--notes"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			countdown, err := client.UpdateCountdown(cmd.Context(), id, in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), countdown)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated countdown %q (id %d)\n", countdown.Name, countdown.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "New countdown name")
	cmd.Flags().StringVar(&due, "due", "", "New due date, YYYY-MM-DD")
	cmd.Flags().StringVar(&notes, "notes", "", "New markdown notes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated countdown as JSON to stdout")
	return cmd
}

func newCountdownsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <countdown-id>",
		Short:   "Delete a countdown",
		Example: "  life countdowns delete 3 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("countdown id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			countdown, err := client.GetCountdown(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				ok, err := confirm(cmd,
					fmt.Sprintf("Delete countdown %q (id %d)?", countdown.Name, countdown.ID))
				if err != nil {
					return err
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteCountdown(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted countdown %q (id %d)\n", countdown.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func printCountdownsTable(out io.Writer, countdowns []api.Countdown) {
	if len(countdowns) == 0 {
		_, _ = fmt.Fprintln(out, "No countdowns.")
		return
	}
	header := []string{"ID", "DUE", "IN"}
	rows := make([][]string, len(countdowns))
	for i, c := range countdowns {
		rows[i] = []string{strconv.Itoa(c.ID), c.DueDate, daysUntil(c.DueDate)}
	}
	nameWidth := max(listWidth-leadingWidth(header, rows), minFreeTextWidth)

	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME")
	for i, c := range countdowns {
		_, _ = fmt.Fprintf(tw, "%s\t%s\n", strings.Join(rows[i], "\t"), truncateTitle(c.Name, nameWidth))
	}
	_ = tw.Flush()
}

func printCountdownDetail(out io.Writer, c api.Countdown) {
	_, _ = fmt.Fprintf(out, "%s\n", c.Name)
	_, _ = fmt.Fprintf(out, "  id:   %d\n", c.ID)
	_, _ = fmt.Fprintf(out, "  due:  %s (%s)\n", c.DueDate, daysUntil(c.DueDate))
	if n := strValue(c.Notes); n != "" {
		_, _ = fmt.Fprintf(out, "  notes: %s\n", n)
	}
}

// daysUntil renders how far a YYYY-MM-DD date is from today on this machine's
// calendar.
func daysUntil(date string) string {
	return daysUntilFrom(date, time.Now())
}

// daysUntilFrom counts from the day now falls on in its own zone. Both days are
// placed at UTC midnight, where every day is 24 hours, so the division is exact.
// Truncating now to 24 hours would count from the UTC day, which is already
// tomorrow every evening west of UTC.
func daysUntilFrom(date string, now time.Time) string {
	due, err := time.Parse(dayLayout, date)
	if err != nil {
		return "?"
	}
	year, month, day := now.Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	days := int(due.Sub(today).Hours() / 24)
	switch {
	case days == 0:
		return "today"
	case days > 0:
		return fmt.Sprintf("in %dd", days)
	default:
		return fmt.Sprintf("%dd ago", -days)
	}
}

// validateDate enforces YYYY-MM-DD so a malformed value fails locally as a usage
// error rather than reaching the API.
func validateDate(s string) error {
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return fmt.Errorf("invalid date %q: want YYYY-MM-DD", s)
	}
	return nil
}
