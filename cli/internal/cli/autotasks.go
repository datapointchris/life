package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
	"github.com/datapointchris/life/cli/internal/prompt"
)

func newAutotasksCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "autotasks",
		Short: "Inspect and manage your recurring task templates",
		Long: "The templates behind your recurring tasks: what respawns, how often, and when\n" +
			"each last ran. The scheduler adds a task from each template on its cadence,\n" +
			"and keeps each template's run count and run dates itself.",
		Example: "  life autotasks list     every template, most recently run first\n" +
			"  life autotasks show 2   one template and its schedule\n" +
			"  life autotasks create --name \"Water plants\" --category chore --frequency Weekly",
	})
	goclikit.WithRecoveryHints(cmd, "List every autotask: life autotasks list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading,
		newAutotasksListCommand(), newAutotasksShowCommand(), newAutotasksVocabularyCommand(),
	)...)
	cmd.AddCommand(inGroup(groupChanging,
		newAutotasksCreateCommand(), newAutotasksEditCommand(), newAutotasksDeleteCommand(),
	)...)
	return cmd
}

func newAutotasksVocabularyCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "vocabulary",
		Short:   "Print what --frequency and --anchor accept",
		Long:    "life tasks categories list prints what --category accepts.",
		Example: "  life autotasks vocabulary",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			vocabulary, err := client.GetAutoTaskVocabulary(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), vocabulary)
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "frequency:  %s\n", strings.Join(vocabulary.Frequency, ", "))
			_, _ = fmt.Fprintf(out, "anchor:     %s\n", strings.Join(vocabulary.Anchor, ", "))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the vocabulary as JSON to stdout")
	return cmd
}

// autotaskFields is the record `autotasks create` builds, in the order it asks,
// with the categories, frequencies and anchors read from the server. edit checks
// its flags against the same validators.
func autotaskFields(ctx context.Context, client *api.Client) ([]prompt.Field, error) {
	categories, err := client.ListTaskCategories(ctx)
	if err != nil {
		return nil, err
	}
	vocabulary, err := client.GetAutoTaskVocabulary(ctx)
	if err != nil {
		return nil, err
	}
	categoryNames := make([]string, len(categories))
	for i, c := range categories {
		categoryNames[i] = c.Name
	}
	return []prompt.Field{
		{Key: "name", Label: "Name"},
		{Key: "category", Label: "Category", Choices: categoryNames, Validate: prompt.OneOf(categoryNames)},
		{
			Key: "frequency", Label: "Frequency",
			Choices: vocabulary.Frequency, Validate: prompt.OneOf(vocabulary.Frequency),
		},
		{
			Key: "anchor", Label: "Anchor", Default: "completion",
			Hint:    "completion counts from the last copy's close; calendar steps from the first run.",
			Choices: vocabulary.Anchor, Validate: prompt.OneOf(vocabulary.Anchor),
		},
		{
			Key: "window-days", Label: "Window in days", Optional: true,
			Hint: "How soon each copy comes up. Blank takes the category's window.", Validate: windowDays,
		},
		{Key: "notes", Label: "Notes", Optional: true},
	}, nil
}

var autotaskFieldKeys = []string{"name", "category", "frequency", "anchor", "window-days", "notes"}

func addAutotaskFlags(cmd *cobra.Command, asked string) {
	f := cmd.Flags()
	f.String("name", "", "Template name"+asked)
	f.String("category", "", "Task category; life tasks categories list lists them"+asked)
	f.String("frequency", "", "How often it recurs; life autotasks vocabulary lists them"+asked)
	f.String("anchor", "", "What the next copy counts from; life autotasks vocabulary lists them")
	f.Int("window-days", 0, "Days before each copy comes up, at least 1 (default the category's window)")
	f.Int("max-concurrent", 0, "Most open copies a calendar template keeps, at least 1")
	f.String("notes", "", "Markdown notes copied to each task")
}

// maxConcurrentFlag reads --max-concurrent, refusing a value below 1.
func maxConcurrentFlag(cmd *cobra.Command) (*int, error) {
	if !cmd.Flags().Changed("max-concurrent") {
		return nil, nil
	}
	n, _ := cmd.Flags().GetInt("max-concurrent")
	if n < 1 {
		return nil, goclikit.UsageError(fmt.Errorf("--max-concurrent must be at least 1"))
	}
	return &n, nil
}

func newAutotasksCreateCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "create [flags]",
		Short: "Add a recurring task template",
		Long: "Pass every field as a flag to create in one shot. Leave --name, --category or\n" +
			"--frequency out at a terminal and the rest are asked for one at a time, with\n" +
			"the choices listed and Tab cycling them. Ctrl-C abandons the template.",
		Example: "  life autotasks create\n" +
			"  life autotasks create --name \"Water plants\" --category chore --frequency Weekly --window-days 3",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			maxConcurrent, err := maxConcurrentFlag(cmd)
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			fields, err := autotaskFields(cmd.Context(), client)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			answers := flagAnswers(cmd, autotaskFieldKeys...)
			if err := validateAnswers(answers, fields); err != nil {
				return goclikit.UsageError(err)
			}
			if missing := missingFlags(answers, "name", "category", "frequency"); len(missing) > 0 {
				if !interactive(cmd) {
					return goclikit.UsageError(fmt.Errorf("%s required — pass them, or run from a terminal to be asked",
						strings.Join(missing, ", ")))
				}
				asked, err := runForm(cmd, prompt.Form{
					Intro:  "Creating a recurring task template. Ctrl-C to abandon it.",
					Fields: unanswered(fields, answers),
				})
				if errors.Is(err, errAborted) {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "\nAborted.")
					return nil
				}
				if err != nil {
					return err
				}
				answers.Merge(asked)
			}
			in := api.AutoTaskCreateInput{
				Name: answers.Get("name"), Category: answers.Get("category"), Frequency: answers.Get("frequency"),
				MaxConcurrent: maxConcurrent,
			}
			applyAutotaskAnswers(&in.Anchor, &in.WindowDays, &in.Notes, answers)
			autotask, err := client.CreateAutoTask(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), autotask)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created autotask %q (id %d, %s)\n", autotask.Name, autotask.ID, autotask.Frequency)
			return nil
		},
	}
	addAutotaskFlags(cmd, " (asked for when omitted)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created template as JSON to stdout")
	return cmd
}

// applyAutotaskAnswers sets the optional fields an answer gave, spelled as the server spells them.
// validateAnswers or the form already ran each validator, so the window parses.
func applyAutotaskAnswers(anchor **string, window **int, notes **string, answers prompt.Answers) {
	if answers.Has("anchor") {
		*anchor = ptr(answers.Get("anchor"))
	}
	if answers.Has("window-days") {
		days, _ := strconv.Atoi(answers.Get("window-days"))
		*window = &days
	}
	if answers.Has("notes") {
		*notes = ptr(answers.Get("notes"))
	}
}

func newAutotasksEditCommand() *cobra.Command {
	var (
		clear  []string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "edit <autotask-id> [flags]",
		Short: "Change fields on a recurring task template",
		Long: "Update only the fields whose flags you pass. Tasks already added keep what\n" +
			"they were given. --notes \"\" empties the notes, and --clear window-days hands\n" +
			"the window back to the category.",
		Example: "  life autotasks edit 2 --frequency Biweekly\n  life autotasks edit 2 --clear window-days",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("autotask id", args[0])
			if err != nil {
				return err
			}
			clearing, err := resolveEditClears(cmd, "autotasks edit", autotaskClearable, clear)
			if err != nil {
				return goclikit.UsageError(err)
			}
			maxConcurrent, err := maxConcurrentFlag(cmd)
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			fields, err := autotaskFields(cmd.Context(), client)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			answers := flagAnswers(cmd, autotaskFieldKeys...)
			if err := validateAnswers(answers, fields); err != nil {
				return goclikit.UsageError(err)
			}
			in := api.AutoTaskUpdateInput{MaxConcurrent: maxConcurrent}
			for key, field := range map[string]**string{"name": &in.Name, "category": &in.Category, "frequency": &in.Frequency} {
				if answers.Has(key) {
					*field = ptr(answers.Get(key))
				}
			}
			applyAutotaskAnswers(&in.Anchor, &in.WindowDays, &in.Notes, answers)
			if in == (api.AutoTaskUpdateInput{}) && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag or --clear"))
			}
			autotask, err := client.UpdateAutoTask(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), autotask)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated autotask %q (id %d)\n", autotask.Name, autotask.ID)
			return nil
		},
	}
	addAutotaskFlags(cmd, "")
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated template as JSON to stdout")
	return cmd
}

// autotaskClearable is every field `autotasks edit --clear` can empty.
var autotaskClearable = []clearableField{{"window-days", "window_days"}, {"notes", "notes"}}

func newAutotasksDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <autotask-id>",
		Short:   "Delete a recurring task template; tasks it added stay",
		Example: "  life autotasks delete 2 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("autotask id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			autotask, err := client.GetAutoTask(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			question := fmt.Sprintf("Delete autotask %q (id %d)? Tasks it already added stay.", autotask.Name, autotask.ID)
			proceed, err := confirmDeletion(cmd, yes, question)
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteAutoTask(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted autotask %q (id %d)\n", autotask.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newAutotasksListCommand() *cobra.Command {
	var (
		asJSON bool
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List recurring task templates",
		Long: "Templates come back most recently run first, so --limit takes the ones that\n" +
			"fired last rather than an arbitrary slice.",
		Example: "  life autotasks list\n  life autotasks list --limit 5\n  life autotasks list --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			autotasks, err := client.ListAutoTasks(cmd.Context(), limitFlag(cmd))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), autotasks)
			}
			printAutotasksTable(cmd.OutOrStdout(), autotasks)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output auto-tasks as JSON to stdout")
	addLimitFlag(cmd, &limit)
	return cmd
}

func newAutotasksShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <autotask-id>",
		Short:   "Show a single recurring task template",
		Example: "  life autotasks show 2",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("autotask id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			autotask, err := client.GetAutoTask(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), autotask)
			}
			printAutotaskDetail(cmd.OutOrStdout(), autotask)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the auto-task as JSON to stdout")
	return cmd
}

func printAutotasksTable(out io.Writer, autotasks []api.AutoTask) {
	if len(autotasks) == 0 {
		_, _ = fmt.Fprintln(out, "No auto-tasks.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tFREQUENCY\tANCHOR\tWINDOW\tMAX\tRUNS\tNAME\tCATEGORY")
	for _, a := range autotasks {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%d\t%s\t%s\n",
			a.ID, a.Frequency, a.Anchor, autotaskWindow(a), a.MaxConcurrent, a.RunCount, a.Name, a.Category)
	}
	_ = tw.Flush()
}

// autotaskWindow names the window a copy gets, which an unset one takes from
// the category.
func autotaskWindow(a api.AutoTask) string {
	if a.WindowDays == nil {
		return "category default"
	}
	return fmt.Sprintf("%d days", *a.WindowDays)
}

func printAutotaskDetail(out io.Writer, a api.AutoTask) {
	_, _ = fmt.Fprintf(out, "%s\n", a.Name)
	_, _ = fmt.Fprintf(out, "  id:          %d\n", a.ID)
	_, _ = fmt.Fprintf(out, "  category:    %s\n", a.Category)
	_, _ = fmt.Fprintf(out, "  frequency:   %s\n", a.Frequency)
	_, _ = fmt.Fprintf(out, "  anchor:      %s\n", a.Anchor)
	_, _ = fmt.Fprintf(out, "  window:      %s\n", autotaskWindow(a))
	_, _ = fmt.Fprintf(out, "  max concur.: %d\n", a.MaxConcurrent)
	_, _ = fmt.Fprintf(out, "  run count:   %d\n", a.RunCount)
	_, _ = fmt.Fprintf(out, "  first run:   %s\n", localDay(a.FirstRunDate))
	_, _ = fmt.Fprintf(out, "  last run:    %s\n", localDay(a.LastRunDate))
	if s := strValue(a.Notes); s != "" {
		_, _ = fmt.Fprintf(out, "  notes:       %s\n", s)
	}
}
