package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

func newAutofunCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "autofun",
		Short: "List and manage the fun list the scheduler draws tasks from",
		Long: "Fun things to do. The autofun job turns items from this list into tasks on\n" +
			"its schedule. Once an item's task is completed, the job's next run marks the\n" +
			"item done.",
		Example: "  life autofun list                       every item not done yet\n" +
			"  life autofun create --name \"Kayak the river\"",
	})
	goclikit.WithRecoveryHints(cmd, "List the fun list: life autofun list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newAutofunListCommand(), newAutofunShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging, newAutofunCreateCommand(), newAutofunEditCommand(), newAutofunDeleteCommand())...)
	return cmd
}

func newAutofunListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List fun items",
		Long:    "With neither flag, every item is listed, done or not.",
		Example: "  life autofun list --open\n  life autofun list --done --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			open, _ := cmd.Flags().GetBool("open")
			done, _ := cmd.Flags().GetBool("done")
			if open && done {
				return goclikit.UsageError(fmt.Errorf("--open and --done ask for opposite halves — pass one, or neither for both"))
			}
			var completed *bool
			if open || done {
				completed = &done
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			items, err := client.ListAutoFun(cmd.Context(), completed)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), items)
			}
			printAutofunTable(cmd.OutOrStdout(), items)
			return nil
		},
	}
	cmd.Flags().Bool("open", false, "Only items not done yet")
	cmd.Flags().Bool("done", false, "Only items already done")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the items as JSON to stdout")
	return cmd
}

func newAutofunShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <autofun-id>",
		Short:   "Show one fun item",
		Example: "  life autofun show 4",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("autofun id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.GetAutoFun(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), item)
			}
			printAutofunDetail(cmd.OutOrStdout(), item)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the item as JSON to stdout")
	return cmd
}

func newAutofunCreateCommand() *cobra.Command {
	var (
		name, notes string
		asJSON      bool
	)
	cmd := &cobra.Command{
		Use:     "create --name <name> [flags]",
		Short:   "Add an item to the fun list",
		Example: "  life autofun create --name \"Kayak the river\" --notes \"rent at the north launch\"",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			if readFlagIntent(f, "name") != flagCarriesValues {
				return goclikit.UsageError(fmt.Errorf("--name is required"))
			}
			in := api.AutoFunCreateInput{Name: name, Notes: valuedStrFlag(f, "notes", &notes)}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.CreateAutoFun(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), item)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created fun item %q (id %d)\n", item.Name, item.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "What to do (required)")
	cmd.Flags().StringVar(&notes, "notes", "", "Notes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created item as JSON to stdout")
	return cmd
}

func newAutofunEditCommand() *cobra.Command {
	var (
		name, notes string
		clear       []string
		asJSON      bool
	)
	cmd := &cobra.Command{
		Use:     "edit <autofun-id> [flags]",
		Short:   "Change fields on a fun item",
		Long:    "Update only the fields whose flags you pass. --notes \"\" or --clear notes empties the notes.",
		Example: "  life autofun edit 4 --name \"Kayak the lake\"",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("autofun id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			clearing, err := resolveEditClears(f, "autofun edit", autofunClearable, clear, "name")
			if err != nil {
				return goclikit.UsageError(err)
			}
			in := api.AutoFunUpdateInput{Name: valuedStrFlag(f, "name", &name), Notes: valuedStrFlag(f, "notes", &notes)}
			if in == (api.AutoFunUpdateInput{}) && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass --name, --notes or --clear"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.UpdateAutoFun(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), item)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated fun item %q (id %d)\n", item.Name, item.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "New name")
	cmd.Flags().StringVar(&notes, "notes", "", "New notes; \"\" empties them")
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated item as JSON to stdout")
	return cmd
}

// autofunClearable is every field `autofun edit --clear` can empty.
var autofunClearable = []clearableField{{"notes", "notes"}}

func newAutofunDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <autofun-id>",
		Short:   "Delete a fun item",
		Example: "  life autofun delete 4 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("autofun id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.GetAutoFun(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			proceed, err := confirmDeletion(cmd, yes, fmt.Sprintf("Delete fun item %q (id %d)?", item.Name, item.ID))
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteAutoFun(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted fun item %q (id %d)\n", item.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func printAutofunTable(out io.Writer, items []api.AutoFun) {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(out, "No fun items.")
		return
	}
	header := []string{"ID", "DONE"}
	rows := make([][]string, len(items))
	for i, item := range items {
		done := "no"
		if item.CompletedDate != nil {
			done = localDay(*item.CompletedDate)
		} else if item.IsCompleted {
			done = "yes"
		}
		rows[i] = []string{strconv.Itoa(item.ID), done}
	}
	nameWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME")
	for i, item := range items {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(item.Name, nameWidth))...)
	}
	_ = tw.Flush()
}

func printAutofunDetail(out io.Writer, item api.AutoFun) {
	_, _ = fmt.Fprintf(out, "%s\n", item.Name)
	_, _ = fmt.Fprintf(out, "  id:     %d\n", item.ID)
	_, _ = fmt.Fprintf(out, "  added:  %s\n", localDay(item.AddedDate))
	if item.CompletedDate != nil {
		_, _ = fmt.Fprintf(out, "  done:   %s\n", localDay(*item.CompletedDate))
	} else {
		_, _ = fmt.Fprintf(out, "  done:   %s\n", yesNo(item.IsCompleted))
	}
	if n := strValue(item.Notes); n != "" {
		_, _ = fmt.Fprintf(out, "  notes:  %s\n", n)
	}
}
