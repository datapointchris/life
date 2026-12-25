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

func newMoneyWastedCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "money-wasted",
		Short: "List and record purchases that went to waste",
		Long:  "Things bought and then wasted: what each cost, when it was bought, and when it\nwent to waste.",
		Example: "  life money-wasted list\n" +
			"  life money-wasted create --item \"Gym membership\" --amount 49.99 --wasted 2026-12-01",
	})
	goclikit.WithRecoveryHints(cmd, "List every entry: life money-wasted list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newMoneyWastedListCommand(), newMoneyWastedShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging,
		newMoneyWastedCreateCommand(), newMoneyWastedEditCommand(), newMoneyWastedDeleteCommand(),
	)...)
	return cmd
}

func newMoneyWastedListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List every entry, most recently wasted first, with the total",
		Example: "  life money-wasted list\n  life money-wasted list --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			entries, err := client.ListMoneyWasted(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), entries)
			}
			printMoneyWastedTable(cmd.OutOrStdout(), entries)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the entries as JSON to stdout")
	return cmd
}

func newMoneyWastedShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <entry-id>",
		Short:   "Show one entry",
		Example: "  life money-wasted show 7",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("entry id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			entry, err := client.GetMoneyWasted(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), entry)
			}
			printMoneyWastedDetail(cmd.OutOrStdout(), entry)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the entry as JSON to stdout")
	return cmd
}

type moneyWastedFlagVars struct {
	item, purchased, wasted, notes string
	amount                         float64
}

func addMoneyWastedFlags(cmd *cobra.Command, v *moneyWastedFlagVars, required string) {
	cmd.Flags().StringVar(&v.item, "item", "", "What was wasted"+required)
	cmd.Flags().Float64Var(&v.amount, "amount", 0, "What it cost"+required)
	cmd.Flags().StringVar(&v.wasted, "wasted", "", "Day it went to waste, YYYY-MM-DD"+required)
	cmd.Flags().StringVar(&v.purchased, "purchased", "", "Day it was bought, YYYY-MM-DD")
	cmd.Flags().StringVar(&v.notes, "notes", "", "Notes")
}

func newMoneyWastedCreateCommand() *cobra.Command {
	var (
		v      moneyWastedFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "create --item <item> --amount <amount> --wasted <YYYY-MM-DD> [flags]",
		Short:   "Record a purchase that went to waste",
		Example: "  life money-wasted create --item \"Gym membership\" --amount 49.99 --wasted 2026-12-01",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			if err := requireFlags(cmd, "item", "amount", "wasted"); err != nil {
				return err
			}
			if err := validateDateFlags(f, "wasted", "purchased"); err != nil {
				return err
			}
			in := api.MoneyWastedCreateInput{
				Item: v.item, Amount: v.amount, DateWasted: v.wasted,
				DatePurchased: valuedStrFlag(f, "purchased", &v.purchased), Notes: valuedStrFlag(f, "notes", &v.notes),
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			entry, err := client.CreateMoneyWasted(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), entry)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Recorded %q at %s (id %d)\n", entry.Item, money(entry.Amount), entry.ID)
			return nil
		},
	}
	addMoneyWastedFlags(cmd, &v, " (required)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created entry as JSON to stdout")
	return cmd
}

func newMoneyWastedEditCommand() *cobra.Command {
	var (
		v      moneyWastedFlagVars
		clear  []string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "edit <entry-id> [flags]",
		Short: "Change fields on an entry",
		Long: "Update only the fields whose flags you pass. --purchased \"\" and --notes \"\"\n" +
			"empty those fields, as --clear purchased and --clear notes do.",
		Example: "  life money-wasted edit 7 --amount 39.99",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("entry id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			clearing, err := resolveEditClears(f, "money-wasted edit", moneyWastedClearable, clear, "item", "wasted")
			if err != nil {
				return goclikit.UsageError(err)
			}
			if err := validateDateFlags(f, "wasted", "purchased"); err != nil {
				return err
			}
			in := api.MoneyWastedUpdateInput{
				Item: valuedStrFlag(f, "item", &v.item), Amount: floatFlag(f, "amount", &v.amount),
				DateWasted:    valuedStrFlag(f, "wasted", &v.wasted),
				DatePurchased: valuedStrFlag(f, "purchased", &v.purchased), Notes: valuedStrFlag(f, "notes", &v.notes),
			}
			if in == (api.MoneyWastedUpdateInput{}) && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag or --clear"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			entry, err := client.UpdateMoneyWasted(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), entry)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated %q (id %d)\n", entry.Item, entry.ID)
			return nil
		},
	}
	addMoneyWastedFlags(cmd, &v, "")
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated entry as JSON to stdout")
	return cmd
}

// moneyWastedClearable is every field `money-wasted edit --clear` can empty.
var moneyWastedClearable = []clearableField{{"purchased", "date_purchased"}, {"notes", "notes"}}

func newMoneyWastedDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <entry-id>",
		Short:   "Delete an entry",
		Example: "  life money-wasted delete 7 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("entry id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			entry, err := client.GetMoneyWasted(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			proceed, err := confirmDeletion(cmd, yes, fmt.Sprintf("Delete %q (id %d)?", entry.Item, entry.ID))
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteMoneyWasted(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted %q (id %d)\n", entry.Item, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func money(amount float64) string {
	return fmt.Sprintf("$%.2f", amount)
}

func printMoneyWastedTable(out io.Writer, entries []api.MoneyWasted) {
	if len(entries) == 0 {
		_, _ = fmt.Fprintln(out, "No entries.")
		return
	}
	header := []string{"ID", "WASTED", "AMOUNT"}
	rows := make([][]string, len(entries))
	var total float64
	for i, e := range entries {
		rows[i] = []string{strconv.Itoa(e.ID), e.DateWasted, money(e.Amount)}
		total += e.Amount
	}
	itemWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tITEM")
	for i, e := range entries {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(e.Item, itemWidth))...)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintf(out, "\n%d entries, %s in all\n", len(entries), money(total))
}

func printMoneyWastedDetail(out io.Writer, e api.MoneyWasted) {
	_, _ = fmt.Fprintf(out, "%s\n", e.Item)
	_, _ = fmt.Fprintf(out, "  id:         %d\n", e.ID)
	_, _ = fmt.Fprintf(out, "  amount:     %s\n", money(e.Amount))
	_, _ = fmt.Fprintf(out, "  wasted:     %s\n", e.DateWasted)
	_, _ = fmt.Fprintf(out, "  purchased:  %s\n", orNone(strValue(e.DatePurchased)))
	if n := strValue(e.Notes); n != "" {
		_, _ = fmt.Fprintf(out, "  notes:      %s\n", n)
	}
}
