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
	"github.com/spf13/pflag"

	"github.com/datapointchris/life/cli/internal/api"
	"github.com/datapointchris/life/cli/internal/prompt"
)

func newBoxPackingCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "box-packing",
		Short: "Boxes packed for a move, and what each one holds",
		Long: "Each box carries a number, a size and the items packed in it. A box is marked\n" +
			"essential, warm or liquid when any of its items is, and adding or deleting an\n" +
			"item updates those marks.",
		Example: "  life box-packing search charger\n" +
			"  life box-packing boxes show 4\n" +
			"  life box-packing items create --box 4 --name \"Phone charger\" --essential",
	})
	goclikit.WithRecoveryHints(cmd, "Find which box holds something: life box-packing search <text>")
	splitReadingFromChanging(cmd)
	cmd.AddGroup(
		&cobra.Group{ID: groupPackedBoxes, Title: "Box commands:"},
		&cobra.Group{ID: groupPackedItems, Title: "Item commands:"},
	)
	cmd.AddCommand(inGroup(groupReading, newBoxPackingSearchCommand(), newBoxPackingVocabularyCommand())...)
	cmd.AddCommand(inGroup(groupPackedBoxes, newPackedBoxesCommand())...)
	cmd.AddCommand(inGroup(groupPackedItems, newPackedItemsCommand())...)
	return cmd
}

func newBoxPackingSearchCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "search <text>",
		Short:   "Find which box holds an item, by part of its name",
		Example: "  life box-packing search charger",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			matches, err := client.SearchBoxItems(cmd.Context(), args[0])
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), matches)
			}
			printBoxItemMatches(cmd.OutOrStdout(), matches)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the matches as JSON to stdout")
	return cmd
}

func newBoxPackingVocabularyCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "vocabulary",
		Short:   "Print the sizes --size accepts",
		Example: "  life box-packing vocabulary",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			vocabulary, err := client.GetBoxVocabulary(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), vocabulary)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "size:  %s\n", strings.Join(vocabulary.Size, ", "))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the vocabulary as JSON to stdout")
	return cmd
}

func newPackedBoxesCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:     "boxes",
		Short:   "List, inspect, and manage packed boxes",
		Example: "  life box-packing boxes list\n  life box-packing boxes show 4",
	})
	goclikit.WithRecoveryHints(cmd, "List every box: life box-packing boxes list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newPackedBoxesListCommand(), newPackedBoxesShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging,
		newPackedBoxesCreateCommand(), newPackedBoxesEditCommand(), newPackedBoxesDeleteCommand(),
	)...)
	return cmd
}

func newPackedBoxesListCommand() *cobra.Command {
	var (
		limit  int
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List boxes by number",
		Example: "  life box-packing boxes list\n  life box-packing boxes list --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			boxes, err := client.ListBoxes(cmd.Context(), limitFlag(cmd))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), boxes)
			}
			printBoxesTable(cmd.OutOrStdout(), boxes)
			return nil
		},
	}
	addLimitFlag(cmd, &limit)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the boxes as JSON to stdout")
	return cmd
}

func newPackedBoxesShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <box-id>",
		Short:   "Show one box and everything packed in it",
		Example: "  life box-packing boxes show 4",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("box id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			box, err := client.GetBox(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), box)
			}
			printBoxDetail(cmd.OutOrStdout(), box)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the box as JSON to stdout")
	return cmd
}

type packedBoxFlagVars struct {
	name, size              string
	number                  int
	essential, warm, liquid bool
}

func addPackedBoxFlags(cmd *cobra.Command, v *packedBoxFlagVars) {
	f := cmd.Flags()
	f.StringVar(&v.name, "name", "", "What the box holds, in a few words")
	f.IntVar(&v.number, "number", 0, "Number written on the box")
	f.StringVar(&v.size, "size", "", "Box size; life box-packing vocabulary lists them")
	f.BoolVar(&v.essential, "essential", false, "Mark the box essential (--essential=false unmarks it)")
	f.BoolVar(&v.warm, "warm", false, "Mark the box warm (--warm=false unmarks it)")
	f.BoolVar(&v.liquid, "liquid", false, "Mark the box liquid (--liquid=false unmarks it)")
}

func (v *packedBoxFlagVars) input(cmd *cobra.Command) api.BoxInput {
	f := cmd.Flags()
	return api.BoxInput{
		Name: valuedStrFlag(f, "name", &v.name), Number: intFlag(f, "number", &v.number),
		Size: valuedStrFlag(f, "size", &v.size), Essential: boolFlagPtr(cmd, "essential"),
		Warm: boolFlagPtr(cmd, "warm"), Liquid: boolFlagPtr(cmd, "liquid"),
	}
}

// packedBoxFields is the record boxes create asks for, with the sizes read from the server.
func packedBoxFields(ctx context.Context, client *api.Client) ([]prompt.Field, error) {
	vocabulary, err := client.GetBoxVocabulary(ctx)
	if err != nil {
		return nil, err
	}
	return []prompt.Field{
		{Key: "name", Label: "Name"},
		{Key: "number", Label: "Number", Validate: prompt.IntAtLeast(1)},
		{Key: "size", Label: "Size", Choices: vocabulary.Size, Validate: prompt.OneOf(vocabulary.Size)},
	}, nil
}

var packedBoxFormKeys = []string{"name", "number", "size"}

func newPackedBoxesCreateCommand() *cobra.Command {
	var (
		v      packedBoxFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "create [flags]",
		Short: "Record a packed box",
		Long: "--name, --number and --size are required. Run it from a terminal with any of\n" +
			"them left out and it asks for each, listing the sizes with Tab cycling them.\n" +
			"A new box holds no items, so it starts unmarked unless a mark flag says otherwise.",
		Example: "  life box-packing boxes create\n" +
			"  life box-packing boxes create --name Kitchen --number 12 --size Medium",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			fields, err := packedBoxFields(cmd.Context(), client)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			answers := flagAnswers(cmd, packedBoxFormKeys...)
			if err := validateAnswers(answers, fields); err != nil {
				return goclikit.UsageError(err)
			}
			if missing := missingFlags(answers, packedBoxFormKeys...); len(missing) > 0 {
				if !interactive(cmd) {
					return goclikit.UsageError(fmt.Errorf("missing required flags: %s", strings.Join(missing, ", ")))
				}
				asked, err := runForm(cmd, prompt.Form{
					Intro:  "Recording a box. Ctrl-C to abandon it.",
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
			number, _ := strconv.Atoi(answers.Get("number"))
			in := api.BoxInput{
				Name: ptr(answers.Get("name")), Number: &number, Size: ptr(answers.Get("size")),
				Essential: &v.essential, Warm: &v.warm, Liquid: &v.liquid,
			}
			box, err := client.CreateBox(cmd.Context(), in)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), box)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created box %s %q (id %d)\n", boxNumber(box), box.Name, box.ID)
			return nil
		},
	}
	addPackedBoxFlags(cmd, &v)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created box as JSON to stdout")
	return cmd
}

func newPackedBoxesEditCommand() *cobra.Command {
	var (
		v      packedBoxFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "edit <box-id> [flags]",
		Short:   "Change fields on a box",
		Long:    "Update only the fields whose flags you pass. Every field holds a value, so none empties.",
		Example: "  life box-packing boxes edit 4 --size Large\n  life box-packing boxes edit 4 --essential=false",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("box id", args[0])
			if err != nil {
				return err
			}
			if _, err := resolveEditClears(cmd.Flags(), "boxes edit", nil, nil, "name", "size"); err != nil {
				return goclikit.UsageError(err)
			}
			in := v.input(cmd)
			if in == (api.BoxInput{}) {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			if in.Size != nil {
				fields, err := packedBoxFields(cmd.Context(), client)
				if err != nil {
					return handleArgumentAPIError(err)
				}
				answers := flagAnswers(cmd, "size")
				if err := validateAnswers(answers, fields); err != nil {
					return goclikit.UsageError(err)
				}
				in.Size = ptr(answers.Get("size"))
			}
			box, err := client.UpdateBox(cmd.Context(), id, in)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), box)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated box %s %q (id %d)\n", boxNumber(box), box.Name, box.ID)
			return nil
		},
	}
	addPackedBoxFlags(cmd, &v)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated box as JSON to stdout")
	return cmd
}

func newPackedBoxesDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <box-id>",
		Short:   "Delete a box; its items stay, in no box",
		Example: "  life box-packing boxes delete 4 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("box id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			box, err := client.GetBox(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			question := fmt.Sprintf("Delete box %s %q (id %d)? Its %d items stay, in no box.", boxNumber(box), box.Name, box.ID, len(box.Items))
			proceed, err := confirmDeletion(cmd, yes, question)
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteBox(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted box %q (id %d)\n", box.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newPackedItemsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:     "items",
		Short:   "List, inspect, and manage packed items",
		Example: "  life box-packing items list --orphans\n  life box-packing items edit 31 --box 7",
	})
	goclikit.WithRecoveryHints(cmd, "List every item: life box-packing items list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newPackedItemsListCommand(), newPackedItemsShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging,
		newPackedItemsCreateCommand(), newPackedItemsEditCommand(), newPackedItemsDeleteCommand(),
	)...)
	return cmd
}

func newPackedItemsListCommand() *cobra.Command {
	var (
		limit   int
		orphans bool
		asJSON  bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List items by name",
		Example: "  life box-packing items list\n  life box-packing items list --orphans",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			var items []api.BoxItem
			if orphans {
				items, err = client.ListOrphanBoxItems(cmd.Context())
			} else {
				items, err = client.ListBoxItems(cmd.Context(), limitFlag(cmd))
			}
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), items)
			}
			printBoxItemsTable(cmd.OutOrStdout(), items)
			return nil
		},
	}
	addLimitFlag(cmd, &limit)
	cmd.Flags().BoolVar(&orphans, "orphans", false, "Only the items in no box, such as those a deleted box left")
	cmd.MarkFlagsMutuallyExclusive("orphans", "limit")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the items as JSON to stdout")
	return cmd
}

func newPackedItemsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <item-id>",
		Short:   "Show one item",
		Example: "  life box-packing items show 31",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("item id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.GetBoxItem(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), item)
			}
			printBoxItemDetail(cmd.OutOrStdout(), item)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the item as JSON to stdout")
	return cmd
}

type packedItemFlagVars struct {
	name                    string
	box                     int
	essential, warm, liquid bool
}

func addPackedItemFlags(cmd *cobra.Command, v *packedItemFlagVars, boxUsage string) {
	f := cmd.Flags()
	f.IntVar(&v.box, "box", 0, boxUsage)
	f.StringVar(&v.name, "name", "", "What the item is")
	f.BoolVar(&v.essential, "essential", false, "Mark the item essential (--essential=false unmarks it)")
	f.BoolVar(&v.warm, "warm", false, "Mark the item warm (--warm=false unmarks it)")
	f.BoolVar(&v.liquid, "liquid", false, "Mark the item liquid (--liquid=false unmarks it)")
}

func (v *packedItemFlagVars) input(cmd *cobra.Command, f *pflag.FlagSet) api.BoxItemInput {
	return api.BoxItemInput{
		BoxID: intFlag(f, "box", &v.box), Name: valuedStrFlag(f, "name", &v.name),
		Essential: boolFlagPtr(cmd, "essential"), Warm: boolFlagPtr(cmd, "warm"), Liquid: boolFlagPtr(cmd, "liquid"),
	}
}

func newPackedItemsCreateCommand() *cobra.Command {
	var (
		v      packedItemFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "create --box <box-id> --name <name> [flags]",
		Short:   "Pack an item into a box",
		Long:    "A mark on the item marks its box too.",
		Example: "  life box-packing items create --box 4 --name \"Phone charger\" --essential",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireFlags(cmd, "box", "name"); err != nil {
				return err
			}
			in := api.BoxItemInput{
				BoxID: &v.box, Name: &v.name, Essential: &v.essential, Warm: &v.warm, Liquid: &v.liquid,
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.CreateBoxItem(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), item)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Packed %q into box id %d (item id %d)\n", item.Name, v.box, item.ID)
			return nil
		},
	}
	addPackedItemFlags(cmd, &v, "Id of the box it goes in (required)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created item as JSON to stdout")
	return cmd
}

func newPackedItemsEditCommand() *cobra.Command {
	var (
		v      packedItemFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "edit <item-id> [flags]",
		Short:   "Change an item, or move it with --box",
		Long:    "Update only the fields whose flags you pass. The marks of the box it leaves and\nthe box it joins follow their items again.",
		Example: "  life box-packing items edit 31 --box 7\n  life box-packing items edit 31 --essential=false",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("item id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			if _, err := resolveEditClears(f, "items edit", nil, nil, "name"); err != nil {
				return goclikit.UsageError(err)
			}
			in := v.input(cmd, f)
			if in == (api.BoxItemInput{}) {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.UpdateBoxItem(cmd.Context(), id, in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), item)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated item %q (id %d)\n", item.Name, item.ID)
			return nil
		},
	}
	addPackedItemFlags(cmd, &v, "Id of the box to move it to")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated item as JSON to stdout")
	return cmd
}

func newPackedItemsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <item-id>",
		Short:   "Delete an item",
		Example: "  life box-packing items delete 31 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("item id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.GetBoxItem(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			proceed, err := confirmDeletion(cmd, yes, fmt.Sprintf("Delete item %q (id %d)?", item.Name, item.ID))
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteBoxItem(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted item %q (id %d)\n", item.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

// boxNumber is the number written on a box, as #12, or - for a box with none.
func boxNumber(b api.Box) string {
	if b.Number == nil {
		return "-"
	}
	return "#" + strconv.Itoa(*b.Number)
}

// packingMarks names the marks set, as "essential warm", or - for none.
func packingMarks(essential, warm, liquid bool) string {
	var marks []string
	for _, m := range []struct {
		set  bool
		name string
	}{{essential, "essential"}, {warm, "warm"}, {liquid, "liquid"}} {
		if m.set {
			marks = append(marks, m.name)
		}
	}
	if len(marks) == 0 {
		return "-"
	}
	return strings.Join(marks, " ")
}

func itemBoxID(item api.BoxItem) string {
	if item.BoxID == nil {
		return "-"
	}
	return strconv.Itoa(*item.BoxID)
}

func printBoxesTable(out io.Writer, boxes []api.Box) {
	if len(boxes) == 0 {
		_, _ = fmt.Fprintln(out, "No boxes.")
		return
	}
	header := []string{"ID", "NUMBER", "SIZE", "ITEMS", "MARKED"}
	rows := make([][]string, len(boxes))
	for i, b := range boxes {
		rows[i] = []string{
			strconv.Itoa(b.ID), boxNumber(b), b.Size, strconv.Itoa(len(b.Items)), packingMarks(b.Essential, b.Warm, b.Liquid),
		}
	}
	nameWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME")
	for i, b := range boxes {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(b.Name, nameWidth))...)
	}
	_ = tw.Flush()
}

func printBoxDetail(out io.Writer, b api.Box) {
	_, _ = fmt.Fprintf(out, "%s %s\n", boxNumber(b), b.Name)
	_, _ = fmt.Fprintf(out, "  id:      %d\n", b.ID)
	_, _ = fmt.Fprintf(out, "  size:    %s\n", b.Size)
	_, _ = fmt.Fprintf(out, "  marked:  %s\n", packingMarks(b.Essential, b.Warm, b.Liquid))
	if len(b.Items) == 0 {
		_, _ = fmt.Fprintln(out, "  items:   none")
		return
	}
	_, _ = fmt.Fprintf(out, "  items:   %d\n", len(b.Items))
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	for _, item := range b.Items {
		marks := ""
		if m := packingMarks(item.Essential, item.Warm, item.Liquid); m != "-" {
			marks = "  (" + m + ")"
		}
		_, _ = fmt.Fprintf(tw, "    %d\t%s%s\n", item.ID, item.Name, marks)
	}
	_ = tw.Flush()
}

func printBoxItemsTable(out io.Writer, items []api.BoxItem) {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(out, "No items.")
		return
	}
	header := []string{"ID", "BOX", "MARKED"}
	rows := make([][]string, len(items))
	for i, item := range items {
		rows[i] = []string{strconv.Itoa(item.ID), itemBoxID(item), packingMarks(item.Essential, item.Warm, item.Liquid)}
	}
	nameWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME")
	for i, item := range items {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(item.Name, nameWidth))...)
	}
	_ = tw.Flush()
}

func printBoxItemDetail(out io.Writer, item api.BoxItem) {
	_, _ = fmt.Fprintf(out, "%s\n", item.Name)
	_, _ = fmt.Fprintf(out, "  id:      %d\n", item.ID)
	_, _ = fmt.Fprintf(out, "  box id:  %s\n", itemBoxID(item))
	_, _ = fmt.Fprintf(out, "  marked:  %s\n", packingMarks(item.Essential, item.Warm, item.Liquid))
}

func printBoxItemMatches(out io.Writer, matches []api.BoxItemMatch) {
	if len(matches) == 0 {
		_, _ = fmt.Fprintln(out, "No packed item matches.")
		return
	}
	header := []string{"BOX", "BOX NAME", "ITEM ID"}
	rows := make([][]string, len(matches))
	for i, m := range matches {
		rows[i] = []string{boxNumber(m.Box), m.Box.Name, strconv.Itoa(m.Item.ID)}
	}
	nameWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tITEM")
	for i, m := range matches {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(m.Item.Name, nameWidth))...)
	}
	_ = tw.Flush()
}
