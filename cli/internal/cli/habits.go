package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
	"github.com/datapointchris/life/cli/internal/prompt"
)

// habitHints and habitAndCategoryHints are the commands that find a valid id
// for the two things a habits verb takes.
var (
	habitHints = []string{"List every habit: life habits list"}

	habitAndCategoryHints = append(slices.Clone(habitHints),
		"List the categories a habit can belong to: life habits categories")
)

func newHabitsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "habits",
		Short: "List, inspect, complete, and manage your habits",
		Long:  "The things you are trying to do every day, grouped into categories, with a\ncompletion recorded each time you do one.",
		Example: "  life habits today       which habits are done today and which are still due\n" +
			"  life habits complete 5  record that you did habit 5\n" +
			"  life habits list        every habit you are tracking",
	})
	goclikit.WithRecoveryHints(cmd, habitHints...)
	splitReadingFromChanging(cmd)
	cmd.AddGroup(&cobra.Group{ID: groupHabitItems, Title: "Checklist commands:"})
	cmd.AddCommand(inGroup(groupReading,
		newHabitsTodayCommand(),
		newHabitsListCommand(),
		newHabitsShowCommand(),
		newHabitsCategoriesCommand(),
		newHabitsCompletedCommand(),
	)...)
	cmd.AddCommand(inGroup(groupChanging,
		// create and edit take a category as well as a habit, so a refusal
		// under either can be about a category the group's hints never mention.
		goclikit.WithRecoveryHints(newHabitsCreateCommand(), habitAndCategoryHints...),
		goclikit.WithRecoveryHints(newHabitsEditCommand(), habitAndCategoryHints...),
		newHabitsDeleteCommand(),
		newHabitsCompleteCommand(),
		newHabitsUncompleteCommand(),
		newHabitsTickCommand(),
		newHabitsUntickCommand(),
	)...)
	cmd.AddCommand(inGroup(groupHabitItems, newHabitItemsCommand())...)
	return cmd
}

// newHabitsTodayCommand is the board you read each morning. It takes no --limit:
// the set is every habit you are currently tracking, so a cap can only hide one
// you still owe. `life overview` is the capped view.
func newHabitsTodayCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "today",
		Short: "Show today's habits — which are done and which are still due",
		Long: "Every habit you are currently tracking, marked done or still due, ordered by\n" +
			"id. The whole set, never an excerpt.\n\n" +
			"The server composes the board and names the day. This sends the machine's IANA\n" +
			"timezone, so the day ends where you are rather than at UTC midnight, and the\n" +
			"header names the zone it was read in. A machine whose zone cannot be read falls\n" +
			"back to the timezone on your profile, which the header then names.",
		Example: "  life habits today\n  life habits today --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			board, err := client.GetHabitsDay(cmd.Context(), "", LocalZoneName())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), board)
			}
			printHabitsDay(cmd.OutOrStdout(), board)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the day's habits as JSON to stdout")
	return cmd
}

// habitTodayRow is one line of the board. ID is the habit's, and is zero for a
// completion that carries no habit_id — a legacy row, or one whose habit has been
// deleted. That is the only row the board cannot hand a handle back for.
type habitTodayRow struct {
	ID       int
	Category string
	Name     string
	Done     bool
}

// habitsDayRows interleaves the due and done halves into one board. The server
// sends both in habit-id order, and merging them on that id is what keeps a
// finished habit in its row rather than moving it to a trailing block.
func habitsDayRows(board api.HabitsDay) []habitTodayRow {
	rows := make([]habitTodayRow, 0, len(board.Due)+len(board.Completed))
	for _, habit := range board.Due {
		rows = append(rows, habitTodayRow{ID: habit.ID, Category: habit.Category.Name, Name: habit.Name})
	}
	for _, completion := range board.Completed {
		row := habitTodayRow{Category: completion.Category.Name, Name: completion.Name, Done: true}
		if completion.HabitID != nil {
			row.ID = *completion.HabitID
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b habitTodayRow) int {
		return cmp.Compare(habitPlacementID(a.ID), habitPlacementID(b.ID))
	})
	return rows
}

// habitPlacementID is the sort key for a board row. Zero means the row records a
// completion carrying no habit_id, so there is no id to place it by and it sorts
// after every row that has one.
func habitPlacementID(habitID int) int {
	if habitID == 0 {
		return math.MaxInt
	}
	return habitID
}

// printHabitsDay renders the board. The header names the zone the day was read
// in, because that zone decides which day is today. A machine that could not
// name its own zone gets the user's preference, and the header names that one.
func printHabitsDay(out io.Writer, board api.HabitsDay) {
	_, _ = fmt.Fprintf(out, "Habits (%d of %d done today, %s)\n", len(board.Completed), board.CurrentTotal, board.Timezone)
	rows := habitsDayRows(board)
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(out, "No current habits. Start one with `life habits create --name ... --category ...`.")
		return
	}
	_, _ = fmt.Fprintln(out)
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tNAME\tDONE\tCATEGORY")
	for _, row := range rows {
		id := ""
		if row.ID != 0 {
			id = strconv.Itoa(row.ID)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", id, row.Name, yesNo(row.Done), row.Category)
	}
	_ = tw.Flush()
	if len(board.Due) > 0 {
		_, _ = fmt.Fprintln(out, "\nComplete one with `life habits complete <id>`.")
	}
	for _, checklist := range board.Checklists {
		_, _ = fmt.Fprintln(out)
		printChecklist(out, checklist)
	}
	if len(board.Checklists) > 0 {
		_, _ = fmt.Fprintln(out, "\nTick an item with `life habits tick <item>`.")
	}
}

func newHabitsListCommand() *cobra.Command {
	var (
		current bool
		limit   int
		asJSON  bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List habits",
		Example: "  life habits list\n  life habits list --current",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			habits, err := client.ListHabits(cmd.Context(), boolFlagPtr(cmd, "current"), limitFlag(cmd))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), habits)
			}
			printHabitsTable(cmd.OutOrStdout(), habits)
			return nil
		},
	}
	cmd.Flags().BoolVar(&current, "current", false, "Filter by current status (--current or --current=false)")
	addLimitFlag(cmd, &limit)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output habits as JSON to stdout")
	return cmd
}

func newHabitsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <habit-id>",
		Short:   "Show a single habit",
		Example: "  life habits show 5",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("habit id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			habit, err := client.GetHabit(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), habit)
			}
			printHabitDetail(cmd.OutOrStdout(), habit)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the habit as JSON to stdout")
	return cmd
}

func newHabitsCreateCommand() *cobra.Command {
	var (
		name      string
		category  string
		isCurrent bool
		minutes   int
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:     "create --name <name> --category <category> [flags]",
		Short:   "Create a new habit",
		Example: "  life habits create --name \"Stretch\" --category Health\n  life habits create --name Meditate --category Health --minutes 20",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" {
				return goclikit.UsageError(fmt.Errorf("--name is required"))
			}
			if !cmd.Flags().Changed("category") {
				return goclikit.UsageError(fmt.Errorf("--category (category name) is required"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			categoryID, err := habitCategoryID(cmd.Context(), client, category)
			if err != nil {
				return err
			}
			in := api.HabitCreateInput{Name: name, CategoryID: categoryID, Minutes: intFlag(cmd.Flags(), "minutes", &minutes)}
			if cmd.Flags().Changed("is-current") {
				in.IsCurrent = &isCurrent
			}
			habit, err := client.CreateHabit(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), habit)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created habit %q (id %d)\n", habit.Name, habit.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Habit name (required)")
	cmd.Flags().StringVar(&category, "category", "", "Category name (required) — life habits categories prints them")
	cmd.Flags().BoolVar(&isCurrent, "is-current", true, "Whether the habit is currently tracked")
	cmd.Flags().IntVar(&minutes, "minutes", 0, habitMinutesUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created habit as JSON to stdout")
	return cmd
}

func newHabitsEditCommand() *cobra.Command {
	var (
		name      string
		category  string
		isCurrent bool
		minutes   int
		clear     []string
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:     "edit <habit-id> [flags]",
		Short:   "Change fields on an existing habit",
		Long:    "Update only the fields whose flags you pass. --clear minutes empties a habit's minutes.",
		Example: "  life habits edit 5 --is-current=false\n  life habits edit 5 --category Health\n  life habits edit 5 --minutes 30\n  life habits edit 5 --clear minutes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("habit id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			clearing, err := resolveEditClears(cmd, "habits edit", habitClearable, clear)
			if err != nil {
				return goclikit.UsageError(err)
			}
			if !f.Changed("name") && !f.Changed("category") && !f.Changed("is-current") && !f.Changed("minutes") && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one of --name/--category/--is-current/--minutes or --clear"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			in := api.HabitUpdateInput{Minutes: intFlag(f, "minutes", &minutes)}
			if f.Changed("name") {
				in.Name = &name
			}
			if f.Changed("category") {
				categoryID, err := habitCategoryID(cmd.Context(), client, category)
				if err != nil {
					return err
				}
				in.CategoryID = &categoryID
			}
			if f.Changed("is-current") {
				in.IsCurrent = &isCurrent
			}
			habit, err := client.UpdateHabit(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), habit)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated habit %q (id %d)\n", habit.Name, habit.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "New habit name")
	cmd.Flags().StringVar(&category, "category", "", "New category name — life habits categories prints them")
	cmd.Flags().BoolVar(&isCurrent, "is-current", true, "Set current-tracking status")
	cmd.Flags().IntVar(&minutes, "minutes", 0, habitMinutesUsage)
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated habit as JSON to stdout")
	return cmd
}

// habitMinutesUsage is the help line of --minutes on create and edit.
const habitMinutesUsage = "Minutes one day's doing of the habit takes, 1 or more"

// habitClearable is every field `habits edit --clear` can empty.
var habitClearable = []clearableField{{"minutes", "minutes"}}

// habitCategoryID resolves --category to the id the habits API takes. The flag
// holds a category name, matched case-insensitively, as every --category in this
// binary does. The names are the ones `life habits categories` prints, and an
// unknown one is refused with the names that would have worked.
func habitCategoryID(ctx context.Context, client *api.Client, name string) (int, error) {
	categories, err := client.ListHabitCategories(ctx, nil, nil)
	if err != nil {
		return 0, handleAPIError(err)
	}
	names := make([]string, len(categories))
	for i, c := range categories {
		names[i] = c.Name
	}
	canonical, err := prompt.OneOf(names)(name)
	if err != nil {
		return 0, goclikit.UsageError(fmt.Errorf("--category: %w", err))
	}
	i := slices.IndexFunc(categories, func(c api.HabitCategory) bool { return c.Name == canonical })
	return categories[i].ID, nil
}

func newHabitsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <habit-id>",
		Short:   "Delete a habit",
		Example: "  life habits delete 5 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("habit id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			habit, err := client.GetHabit(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				ok, err := confirm(cmd,
					fmt.Sprintf("Delete habit %q (id %d)?", habit.Name, habit.ID))
				if err != nil {
					return err
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteHabit(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted habit %q (id %d)\n", habit.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newHabitsCompleteCommand() *cobra.Command {
	var (
		date   string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "complete <habit-id> [--date YYYY-MM-DD]",
		Short: "Record a completion of a habit",
		Long: "Mark a habit done, by default today on this machine's calendar. Fetches the\n" +
			"habit, then records a completion carrying its id alongside the name and\n" +
			"category it had at the time.\n\n" +
			"--date fills in a day you forgot. A future day is rejected.",
		Example: "  # done just now\n  life habits complete 5\n\n" +
			"  # a day you forgot to record\n  life habits complete 5 --date 2026-08-21",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("habit id", args[0])
			if err != nil {
				return err
			}
			completeDate, err := habitCompleteDate(date, time.Now())
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			habit, err := client.GetHabit(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			completed, err := client.CompleteHabit(cmd.Context(), api.HabitCompletedCreateInput{
				HabitID:      &habit.ID,
				Name:         habit.Name,
				CategoryID:   habit.CategoryID,
				CompleteDate: completeDate,
			})
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), completed)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Completed habit %q on %s (completion id %d)\n",
				completed.Name, completed.CompleteDate, completed.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "Day the habit was done (YYYY-MM-DD); defaults to today")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the completion as JSON to stdout")
	return cmd
}

func newHabitsUncompleteCommand() *cobra.Command {
	var (
		date         string
		completionID int
		asJSON       bool
	)
	cmd := &cobra.Command{
		Use:   "uncomplete (<habit-id> [--date YYYY-MM-DD] | --completion <completion-id>)",
		Short: "Remove a completion of a habit",
		Long: "Take back a completion recorded by mistake. Given a habit, it removes that\n" +
			"habit's completion on a day, by default today on this machine's calendar, and\n" +
			"the newest one where the day holds several. --completion names the completion\n" +
			"itself, by the id `life habits complete` and `life habits completed` print.\n\n" +
			"A checklist habit's ticks stay as they are; `life habits untick` removes those.",
		Example: "  # the habit you completed by mistake today\n  life habits uncomplete 5\n\n" +
			"  # the same on an earlier day\n  life habits uncomplete 5 --date 2026-08-21\n\n" +
			"  # one completion by its own id\n  life habits uncomplete --completion 412",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			byCompletion := cmd.Flags().Changed("completion")
			switch {
			case byCompletion && len(args) == 1:
				return goclikit.UsageError(fmt.Errorf("pass a habit id or --completion, not both"))
			case byCompletion && cmd.Flags().Changed("date"):
				return goclikit.UsageError(fmt.Errorf("--date picks a habit's completion by day, so it does not go with --completion"))
			case !byCompletion && len(args) == 0:
				return goclikit.UsageError(fmt.Errorf("pass a habit id, or --completion with a completion id"))
			}
			var (
				habitID int
				day     string
				err     error
			)
			if !byCompletion {
				if habitID, err = parseIntArg("habit id", args[0]); err != nil {
					return err
				}
				if day, err = habitCompleteDate(date, time.Now()); err != nil {
					return err
				}
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			var completion api.HabitCompleted
			if byCompletion {
				if completion, err = client.GetCompletedHabit(cmd.Context(), completionID); err != nil {
					return handleAPIError(err)
				}
			} else {
				board, err := client.GetHabitsDay(cmd.Context(), day, LocalZoneName())
				if err != nil {
					return handleAPIError(err)
				}
				var found bool
				if completion, found = latestCompletion(board, habitID); !found {
					return fmt.Errorf("habit %d has no completion on %s", habitID, day)
				}
			}
			if err := client.DeleteCompletedHabit(cmd.Context(), completion.ID); err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), completion)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Removed the completion of habit %q on %s (completion id %d)\n",
				completion.Name, completion.CompleteDate, completion.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "Day of the completion to remove (YYYY-MM-DD); defaults to today")
	cmd.Flags().IntVar(&completionID, "completion", 0, "Id of the completion to remove, in place of a habit id")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the removed completion as JSON to stdout")
	return cmd
}

// latestCompletion picks the completion of a habit that uncomplete removes from
// a day's board: the one with the highest id, because nothing stops a habit
// being completed twice on one day.
func latestCompletion(board api.HabitsDay, habitID int) (api.HabitCompleted, bool) {
	var (
		latest api.HabitCompleted
		found  bool
	)
	for _, completion := range board.Completed {
		if completion.HabitID == nil || *completion.HabitID != habitID {
			continue
		}
		if !found || completion.ID > latest.ID {
			latest, found = completion, true
		}
	}
	return latest, found
}

// errDateFormat and errDateInFuture are the two ways --date is refused. They are
// sentinels so a caller branches on which refusal it hit rather than on the wording.
var (
	errDateFormat   = errors.New("--date is not a calendar day")
	errDateInFuture = errors.New("--date is in the future")
)

// habitCompleteDate resolves --date against now into the YYYY-MM-DD day sent to
// the API. Empty means today in now's zone. A day after today is refused,
// because a habit cannot have been done yet.
func habitCompleteDate(date string, now time.Time) (string, error) {
	today := now.Format(dayLayout)
	if date == "" {
		return today, nil
	}
	day, err := time.Parse(dayLayout, date)
	if err != nil {
		return "", goclikit.UsageError(fmt.Errorf("%w: %q — expected YYYY-MM-DD", errDateFormat, date))
	}
	// YYYY-MM-DD compares as a string in calendar order.
	normalized := day.Format(dayLayout)
	if normalized > today {
		return "", goclikit.UsageError(fmt.Errorf("%w: %s — a habit cannot be completed ahead of time", errDateInFuture, date))
	}
	return normalized, nil
}

func newHabitsCategoriesCommand() *cobra.Command {
	var (
		current bool
		asJSON  bool
	)
	cmd := &cobra.Command{
		Use:     "categories",
		Short:   "List habit categories",
		Example: "  life habits categories\n  life habits categories --current",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			categories, err := client.ListHabitCategories(cmd.Context(), boolFlagPtr(cmd, "current"), nil)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), categories)
			}
			printHabitCategoriesTable(cmd.OutOrStdout(), categories)
			return nil
		},
	}
	cmd.Flags().BoolVar(&current, "current", false, "Filter by current status")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output categories as JSON to stdout")
	return cmd
}

func newHabitsCompletedCommand() *cobra.Command {
	var (
		first  bool
		last   bool
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "completed",
		Short:   "List habit completions",
		Long:    "List completions. With no flags, all are returned; --first/--last give the\nsingle earliest/most-recent; --since/--until bound the day of a completion.",
		Example: "  life habits completed --last\n  life habits completed --since 1w",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			window, err := readWindow(cmd)
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			pick := api.AllCompletions
			if first {
				pick = api.FirstCompletion
			} else if last {
				pick = api.LastCompletion
			}
			completed, err := client.ListCompletedHabits(cmd.Context(), window, api.DayZone(LocalZoneName()), pick)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), completed)
			}
			printHabitCompletedTable(cmd.OutOrStdout(), completed)
			return nil
		},
	}
	addWindowFlags(cmd, "completions")
	cmd.Flags().BoolVar(&first, "first", false, "Only the earliest completion")
	cmd.Flags().BoolVar(&last, "last", false, "Only the most recent completion")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output completions as JSON to stdout")
	return cmd
}

// boolFlagPtr returns a *bool for a bool flag: nil when unset (so the caller
// omits the filter), or a pointer to its value when the user passed it.
func boolFlagPtr(cmd *cobra.Command, name string) *bool {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	v, _ := cmd.Flags().GetBool(name)
	return &v
}

func printHabitsTable(out io.Writer, habits []api.Habit) {
	if len(habits) == 0 {
		_, _ = fmt.Fprintln(out, "No habits.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tNAME\tCURRENT\tCATEGORY")
	for _, h := range habits {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", h.ID, h.Name, yesNo(h.IsCurrent), h.Category.Name)
	}
	_ = tw.Flush()
}

func printHabitDetail(out io.Writer, h api.Habit) {
	_, _ = fmt.Fprintf(out, "%s\n", h.Name)
	_, _ = fmt.Fprintf(out, "  id:       %d\n", h.ID)
	_, _ = fmt.Fprintf(out, "  category: %s (id %d)\n", h.Category.Name, h.CategoryID)
	_, _ = fmt.Fprintf(out, "  current:  %s\n", yesNo(h.IsCurrent))
	if h.Minutes != nil {
		_, _ = fmt.Fprintf(out, "  minutes:  %d\n", *h.Minutes)
	}
}

func printHabitCategoriesTable(out io.Writer, categories []api.HabitCategory) {
	if len(categories) == 0 {
		_, _ = fmt.Fprintln(out, "No habit categories.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tNAME\tCURRENT")
	for _, c := range categories {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\n", c.ID, c.Name, yesNo(c.IsCurrent))
	}
	_ = tw.Flush()
}

func printHabitCompletedTable(out io.Writer, completed []api.HabitCompleted) {
	if len(completed) == 0 {
		_, _ = fmt.Fprintln(out, "No completions.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tNAME\tDATE\tCATEGORY")
	for _, c := range completed {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", c.ID, c.Name, c.CompleteDate, c.Category.Name)
	}
	_ = tw.Flush()
}
