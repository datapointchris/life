package cli

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

func newEventsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "events",
		Short: "List, inspect, and manage your events",
		Long:  "Dated happenings you might attend, each with a venue, a cost, and whether\nyou have said yes.",
		Example: "  life events list                        what is coming up, soonest first\n" +
			"  life events list --when past --limit 3  the three most recent past events\n" +
			"  life events show 3                      one event in full",
	})
	goclikit.WithRecoveryHints(cmd, "List every event: life events list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newEventsListCommand(), newEventsShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging,
		newEventsCreateCommand(),
		newEventsEditCommand(),
		newEventsAttendCommand(),
		newEventsDeleteCommand(),
	)...)
	return cmd
}

func newEventsListCommand() *cobra.Command {
	var (
		asJSON bool
		when   string
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the events from today onward",
		Long: "Events from today onward, soonest first. Past events are hidden until --when\n" +
			"asks for them: past is most recent first, and all is every event in date order.\n" +
			"Each event is placed by its own wall clock resolved against its zone, and today\n" +
			"is this machine's.\n" +
			"\n" +
			"--limit takes from the front of that order: the next events coming up, or\n" +
			"the latest ones that happened.",
		Example: "  life events list\n  life events list --limit 5\n" +
			"  life events list --when past --limit 3\n  life events list --when all --json",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope := api.EventScope(when)
			if !slices.Contains(api.EventScopes, scope) {
				return goclikit.UsageError(fmt.Errorf("--when must be one of: %s", joinEventScopes()))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			events, err := client.ListEvents(cmd.Context(), scope, api.DayZone(LocalZoneName()), limitFlag(cmd))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), events)
			}
			printEventsTable(cmd.OutOrStdout(), events, scope)
			if scope == api.EventsUpcoming {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "\nPast events are hidden: life events list --when all")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output events as JSON to stdout")
	cmd.Flags().StringVar(&when, "when", string(api.EventsUpcoming), "One of: "+joinEventScopes())
	addLimitFlag(cmd, &limit)
	return cmd
}

func joinEventScopes() string {
	names := make([]string, len(api.EventScopes))
	for i, scope := range api.EventScopes {
		names[i] = string(scope)
	}
	return strings.Join(names, ", ")
}

func newEventsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <event-id>",
		Short:   "Show a single event",
		Example: "  life events show 7",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("event id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			event, err := client.GetEvent(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), event)
			}
			printEventDetail(cmd.OutOrStdout(), event)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the event as JSON to stdout")
	return cmd
}

func newEventsCreateCommand() *cobra.Command {
	var (
		name      string
		date      string
		venue     string
		cost      float64
		attending bool
		url       string
		notes     string
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:     "create --name <name> --date <when> --venue <venue> [flags]",
		Short:   "Create a new event",
		Example: "  life events create --name \"Show\" --date \"2026-09-01 20:00\" --venue \"The Hall\" --cost 45 --attending",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" {
				return goclikit.UsageError(fmt.Errorf("--name is required"))
			}
			if date == "" {
				return goclikit.UsageError(fmt.Errorf("--date is required"))
			}
			if venue == "" {
				return goclikit.UsageError(fmt.Errorf("--venue is required"))
			}
			in := api.EventCreateInput{Name: name, Date: date, Venue: venue, Cost: cost, Attending: attending}
			if cmd.Flags().Changed("url") {
				in.URL = &url
			}
			if cmd.Flags().Changed("notes") {
				in.Notes = &notes
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			event, err := client.CreateEvent(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), event)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created event %q at %s (id %d)\n", event.Name, api.EventWhen(event), event.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Event name (required)")
	cmd.Flags().StringVar(&date, "date", "", "Event date/time, e.g. \"2026-09-01 20:00\" (required)")
	cmd.Flags().StringVar(&venue, "venue", "", "Venue (required)")
	cmd.Flags().Float64Var(&cost, "cost", 0, "Cost, saved as 0 when omitted")
	cmd.Flags().BoolVar(&attending, "attending", false, "Whether you are attending")
	cmd.Flags().StringVar(&url, "url", "", "Event URL")
	cmd.Flags().StringVar(&notes, "notes", "", "Markdown notes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created event as JSON to stdout")
	return cmd
}

func newEventsEditCommand() *cobra.Command {
	var (
		name      string
		date      string
		venue     string
		cost      float64
		attending bool
		url       string
		notes     string
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:     "edit <event-id> [flags]",
		Short:   "Change fields on an existing event",
		Long:    "Update only the fields whose flags you pass.",
		Example: "  life events edit 7 --cost 50 --attending",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("event id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			in := api.EventUpdateInput{}
			if f.Changed("name") {
				in.Name = &name
			}
			if f.Changed("date") {
				in.Date = &date
			}
			if f.Changed("venue") {
				in.Venue = &venue
			}
			if f.Changed("cost") {
				in.Cost = &cost
			}
			if f.Changed("attending") {
				in.Attending = &attending
			}
			if f.Changed("url") {
				in.URL = &url
			}
			if f.Changed("notes") {
				in.Notes = &notes
			}
			if (in == api.EventUpdateInput{}) {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			event, err := client.UpdateEvent(cmd.Context(), id, in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), event)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated event %q (id %d)\n", event.Name, event.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "New event name")
	cmd.Flags().StringVar(&date, "date", "", "New date/time")
	cmd.Flags().StringVar(&venue, "venue", "", "New venue")
	cmd.Flags().Float64Var(&cost, "cost", 0, "New cost")
	cmd.Flags().BoolVar(&attending, "attending", false, "Set attendance")
	cmd.Flags().StringVar(&url, "url", "", "New URL")
	cmd.Flags().StringVar(&notes, "notes", "", "New markdown notes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated event as JSON to stdout")
	return cmd
}

func newEventsAttendCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "attend <event-id>",
		Short:   "Mark yourself as attending an event",
		Example: "  life events attend 7",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("event id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			event, err := client.AttendEvent(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), event)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Attending event %q (id %d)\n", event.Name, event.ID)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the event as JSON to stdout")
	return cmd
}

func newEventsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <event-id>",
		Short:   "Delete an event",
		Example: "  life events delete 7 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("event id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			event, err := client.GetEvent(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				ok, err := confirm(cmd,
					fmt.Sprintf("Delete event %q (id %d)?", event.Name, event.ID))
				if err != nil {
					return err
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteEvent(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted event %q (id %d)\n", event.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func printEventsTable(out io.Writer, events []api.Event, scope api.EventScope) {
	if len(events) == 0 {
		switch scope {
		case api.EventsUpcoming:
			_, _ = fmt.Fprintln(out, "No upcoming events.")
		case api.EventsPast:
			_, _ = fmt.Fprintln(out, "No past events.")
		default:
			_, _ = fmt.Fprintln(out, "No events.")
		}
		return
	}
	header := []string{"ID", "DATE", "GOING"}
	rows := make([][]string, len(events))
	nameNeed, venueNeed := len("NAME"), len("VENUE")
	for i, e := range events {
		rows[i] = []string{strconv.Itoa(e.ID), api.EventWhen(e), yesNo(e.Attending)}
		nameNeed = max(nameNeed, utf8.RuneCountInString(strings.Join(strings.Fields(e.Name), " ")))
		venueNeed = max(venueNeed, utf8.RuneCountInString(strings.Join(strings.Fields(e.Venue), " ")))
	}
	// NAME takes the free columns first and VENUE what is left, down to the
	// width that keeps a venue readable, so the venue wraps before the name does.
	free := listWidth() - leadingWidth(header, rows) - columnGap
	venueWidth := max(min(venueNeed, eventVenueWidth, free-nameNeed), min(venueNeed, minFreeTextWidth))
	nameWidth := max(free-venueWidth, minFreeTextWidth)

	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME\tVENUE")
	for i, e := range events {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(e.Name, nameWidth), wrapCell(e.Venue, venueWidth))...)
	}
	_ = tw.Flush()
}

// eventVenueWidth is the most of an events table row VENUE takes before it
// wraps, which fits most venue names whole.
const eventVenueWidth = 20

func printEventDetail(out io.Writer, e api.Event) {
	_, _ = fmt.Fprintf(out, "%s\n", e.Name)
	_, _ = fmt.Fprintf(out, "  id:        %d\n", e.ID)
	_, _ = fmt.Fprintf(out, "  date:      %s\n", api.EventWhen(e))
	_, _ = fmt.Fprintf(out, "  venue:     %s\n", e.Venue)
	_, _ = fmt.Fprintf(out, "  cost:      %.2f\n", e.Cost)
	_, _ = fmt.Fprintf(out, "  attending: %s\n", yesNo(e.Attending))
	if u := strValue(e.URL); u != "" {
		_, _ = fmt.Fprintf(out, "  url:       %s\n", u)
	}
	if n := strValue(e.Notes); n != "" {
		_, _ = fmt.Fprintf(out, "  notes:     %s\n", n)
	}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
