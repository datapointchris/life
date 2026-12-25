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

func newDurationsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "durations",
		Short: "List and manage spans of time, and the notes along them",
		Long: "A duration is a named span of days, such as a job or a place lived, open\n" +
			"until it has an end day. Notes mark dated moments along it.",
		Example: "  life durations list\n" +
			"  life durations create --name \"Lived in Denver\" --start 2024-06-01\n" +
			"  life durations notes create 3 --date 2025-01-10 --content \"Moved apartments\"",
	})
	goclikit.WithRecoveryHints(cmd, "List every duration: life durations list")
	splitReadingFromChanging(cmd)
	cmd.AddGroup(&cobra.Group{ID: groupDurationNotes, Title: "Note commands:"})
	cmd.AddCommand(inGroup(groupReading, newDurationsListCommand(), newDurationsShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging,
		newDurationsCreateCommand(), newDurationsEditCommand(), newDurationsDeleteCommand(),
	)...)
	cmd.AddCommand(inGroup(groupDurationNotes, newDurationNotesCommand())...)
	return cmd
}

func newDurationsListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List every duration, earliest start first",
		Example: "  life durations list\n  life durations list --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			durations, err := client.ListDurations(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), durations)
			}
			printDurationsTable(cmd.OutOrStdout(), durations)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the durations as JSON to stdout")
	return cmd
}

func newDurationsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <duration-id>",
		Short:   "Show one duration and its notes",
		Example: "  life durations show 3",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("duration id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			duration, err := client.GetDuration(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), duration)
			}
			printDurationDetail(cmd.OutOrStdout(), duration)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the duration as JSON to stdout")
	return cmd
}

type durationFlagVars struct {
	name, start, end, notes, color string
}

func addDurationFlags(cmd *cobra.Command, v *durationFlagVars, required string) {
	cmd.Flags().StringVar(&v.name, "name", "", "What the span is"+required)
	cmd.Flags().StringVar(&v.start, "start", "", "First day, YYYY-MM-DD"+required)
	cmd.Flags().StringVar(&v.end, "end", "", "Last day, YYYY-MM-DD; none while it is ongoing")
	cmd.Flags().StringVar(&v.notes, "notes", "", "Notes")
	cmd.Flags().StringVar(&v.color, "color", "", "The color the web page draws it in, such as #4a9")
}

func newDurationsCreateCommand() *cobra.Command {
	var (
		v      durationFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "create --name <name> --start <YYYY-MM-DD> [flags]",
		Short:   "Start a duration",
		Example: "  life durations create --name \"Lived in Denver\" --start 2024-06-01",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			if err := requireFlags(cmd, "name", "start"); err != nil {
				return err
			}
			if err := validateDateFlags(f, "start", "end"); err != nil {
				return err
			}
			in := api.DurationCreateInput{
				Name: v.name, StartDate: v.start, EndDate: valuedStrFlag(f, "end", &v.end),
				Notes: valuedStrFlag(f, "notes", &v.notes), Color: valuedStrFlag(f, "color", &v.color),
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			duration, err := client.CreateDuration(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), duration)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created duration %q from %s (id %d)\n", duration.Name, duration.StartDate, duration.ID)
			return nil
		},
	}
	addDurationFlags(cmd, &v, " (required)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created duration as JSON to stdout")
	return cmd
}

func newDurationsEditCommand() *cobra.Command {
	var (
		v      durationFlagVars
		clear  []string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "edit <duration-id> [flags]",
		Short: "Change fields on a duration",
		Long: "Update only the fields whose flags you pass. --end, --notes and --color take\n" +
			"\"\" to empty the field, as --clear does, so --end \"\" reopens a duration.",
		Example: "  life durations edit 3 --end 2026-11-30\n  life durations edit 3 --clear end",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("duration id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			clearing, err := resolveEditClears(f, "durations edit", durationClearable, clear, "name", "start")
			if err != nil {
				return goclikit.UsageError(err)
			}
			if err := validateDateFlags(f, "start", "end"); err != nil {
				return err
			}
			in := api.DurationUpdateInput{
				Name: valuedStrFlag(f, "name", &v.name), StartDate: valuedStrFlag(f, "start", &v.start),
				EndDate: valuedStrFlag(f, "end", &v.end), Notes: valuedStrFlag(f, "notes", &v.notes),
				Color: valuedStrFlag(f, "color", &v.color),
			}
			if in == (api.DurationUpdateInput{}) && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag or --clear"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			duration, err := client.UpdateDuration(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), duration)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated duration %q (id %d)\n", duration.Name, duration.ID)
			return nil
		},
	}
	addDurationFlags(cmd, &v, "")
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated duration as JSON to stdout")
	return cmd
}

// durationClearable is every field `durations edit --clear` can empty.
var durationClearable = []clearableField{{"end", "end_date"}, {"notes", "notes"}, {"color", "color"}}

func newDurationsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <duration-id>",
		Short:   "Delete a duration and its notes",
		Example: "  life durations delete 3 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("duration id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			duration, err := client.GetDuration(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			prompt := fmt.Sprintf("Delete duration %q (id %d) and its %d notes?", duration.Name, duration.ID, len(duration.DurationNotes))
			proceed, err := confirmDeletion(cmd, yes, prompt)
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteDuration(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted duration %q (id %d)\n", duration.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newDurationNotesCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:     "notes",
		Short:   "Add, change, and delete the dated notes on a duration",
		Long:    "durations show lists a duration's notes with their ids.",
		Example: "  life durations notes create 3 --date 2025-01-10 --content \"Moved apartments\"",
	})
	cmd.AddCommand(newDurationNotesCreateCommand(), newDurationNotesEditCommand(), newDurationNotesDeleteCommand())
	return cmd
}

func newDurationNotesCreateCommand() *cobra.Command {
	var (
		date, content string
		asJSON        bool
	)
	cmd := &cobra.Command{
		Use:     "create <duration-id> --content <text> [--date <YYYY-MM-DD>]",
		Short:   "Add a note to a duration",
		Long:    "--date defaults to today on this machine's calendar.",
		Example: "  life durations notes create 3 --content \"Moved apartments\" --date 2025-01-10",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("duration id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			if err := requireFlags(cmd, "content"); err != nil {
				return err
			}
			if err := validateDateFlags(f, "date"); err != nil {
				return err
			}
			if readFlagIntent(f, "date") != flagCarriesValues {
				date = localDay(time.Now())
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			note, err := client.CreateDurationNote(cmd.Context(), id, api.DurationNoteCreateInput{Date: date, Content: content})
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), note)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Added note %d on %s to duration %d\n", note.ID, note.Date, id)
			return nil
		},
	}
	cmd.Flags().StringVar(&content, "content", "", "The note (required)")
	cmd.Flags().StringVar(&date, "date", "", "Day the note marks, YYYY-MM-DD")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created note as JSON to stdout")
	return cmd
}

func newDurationNotesEditCommand() *cobra.Command {
	var (
		date, content string
		asJSON        bool
	)
	cmd := &cobra.Command{
		Use:     "edit <duration-id> <note-id> [flags]",
		Short:   "Change a note's day or text",
		Example: "  life durations notes edit 3 12 --date 2025-01-11",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, noteID, err := durationAndNoteIDs(args)
			if err != nil {
				return err
			}
			f := cmd.Flags()
			if _, err := resolveEditClears(f, "durations notes edit", nil, nil, "date", "content"); err != nil {
				return goclikit.UsageError(err)
			}
			if err := validateDateFlags(f, "date"); err != nil {
				return err
			}
			in := api.DurationNoteUpdateInput{Date: valuedStrFlag(f, "date", &date), Content: valuedStrFlag(f, "content", &content)}
			if in == (api.DurationNoteUpdateInput{}) {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass --date or --content"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			note, err := client.UpdateDurationNote(cmd.Context(), id, noteID, in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), note)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated note %d on duration %d\n", note.ID, id)
			return nil
		},
	}
	cmd.Flags().StringVar(&content, "content", "", "New text")
	cmd.Flags().StringVar(&date, "date", "", "New day, YYYY-MM-DD")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated note as JSON to stdout")
	return cmd
}

func newDurationNotesDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <duration-id> <note-id>",
		Short:   "Delete a note",
		Example: "  life durations notes delete 3 12 --yes",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, noteID, err := durationAndNoteIDs(args)
			if err != nil {
				return err
			}
			proceed, err := confirmDeletion(cmd, yes, fmt.Sprintf("Delete note %d on duration %d?", noteID, id))
			if err != nil || !proceed {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if err := client.DeleteDurationNote(cmd.Context(), id, noteID); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted note %d on duration %d\n", noteID, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func durationAndNoteIDs(args []string) (int, int, error) {
	id, err := parseIntArg("duration id", args[0])
	if err != nil {
		return 0, 0, err
	}
	noteID, err := parseIntArg("note id", args[1])
	if err != nil {
		return 0, 0, err
	}
	return id, noteID, nil
}

func durationSpan(d api.Duration) string {
	end := "ongoing"
	if d.EndDate != nil {
		end = *d.EndDate
	}
	return d.StartDate + " to " + end
}

func printDurationsTable(out io.Writer, durations []api.Duration) {
	if len(durations) == 0 {
		_, _ = fmt.Fprintln(out, "No durations.")
		return
	}
	header := []string{"ID", "SPAN", "NOTES"}
	rows := make([][]string, len(durations))
	for i, d := range durations {
		rows[i] = []string{strconv.Itoa(d.ID), durationSpan(d), strconv.Itoa(len(d.DurationNotes))}
	}
	nameWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME")
	for i, d := range durations {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(d.Name, nameWidth))...)
	}
	_ = tw.Flush()
}

func printDurationDetail(out io.Writer, d api.Duration) {
	_, _ = fmt.Fprintf(out, "%s\n", d.Name)
	_, _ = fmt.Fprintf(out, "  id:     %d\n", d.ID)
	_, _ = fmt.Fprintf(out, "  span:   %s\n", durationSpan(d))
	if c := strValue(d.Color); c != "" {
		_, _ = fmt.Fprintf(out, "  color:  %s\n", c)
	}
	if n := strValue(d.Notes); n != "" {
		_, _ = fmt.Fprintf(out, "  notes:  %s\n", n)
	}
	if len(d.DurationNotes) == 0 {
		return
	}
	_, _ = fmt.Fprintln(out, "  dated notes:")
	for _, note := range d.DurationNotes {
		_, _ = fmt.Fprintf(out, "    %d  %s  %s\n", note.ID, note.Date, note.Content)
	}
}
