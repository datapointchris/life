package cli

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

func newRecordChangesCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "record-changes",
		Short: "Read the writes to life's records, and who made each",
		Long: "The audit trail lists each insert, update and delete with the columns it\n" +
			"changed and who made it: your login, a service client, or a scheduled job.\n" +
			"Tables and columns that opt out of the trail never appear, jobs among them.",
		Example: "  life record-changes list --table tasks --record 42   one task's history\n" +
			"  life record-changes list --actor jobs/autotasks       what the autotasks job wrote",
	})
	goclikit.WithRecoveryHints(cmd, "List the latest writes: life record-changes list")
	cmd.AddCommand(newRecordChangesListCommand())
	return cmd
}

func newRecordChangesListCommand() *cobra.Command {
	var (
		filter api.RecordChangeFilter
		asJSON bool
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List writes newest first",
		Long: "--table takes a table's full name, schema included where it has one, such as\n" +
			"tasks or coffee.coffee_shops. --json carries each write's columns with their\n" +
			"old and new values.",
		Example: "  life record-changes list\n" +
			"  life record-changes list --table habits.completed --since 7d\n" +
			"  life record-changes list --table tasks --record 42 --json",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			window, err := readWindow(cmd)
			if err != nil {
				return err
			}
			filter.Window = window
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			changes, err := client.ListRecordChanges(cmd.Context(), filter, limitFlag(cmd))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), changes)
			}
			printRecordChanges(cmd.OutOrStdout(), changes)
			return nil
		},
	}
	cmd.Flags().StringVar(&filter.Table, "table", "", "Only writes to this table, such as tasks")
	cmd.Flags().StringVar(&filter.Record, "record", "", "Only writes to the row with this id")
	cmd.Flags().StringVar(&filter.Actor, "actor", "", "Only writes by this email, client id, or jobs/<kind>")
	addWindowFlags(cmd, "writes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the writes as JSON to stdout")
	addServerCappedLimitFlag(cmd, &limit, 100)
	return cmd
}

func printRecordChanges(out io.Writer, changes []api.RecordChange) {
	if len(changes) == 0 {
		_, _ = fmt.Fprintln(out, "No writes.")
		return
	}
	header := []string{"ID", "AT", "OPERATION", "TABLE", "RECORD", "ACTOR"}
	rows := make([][]string, len(changes))
	for i, c := range changes {
		rows[i] = []string{
			strconv.Itoa(c.ID), localMinuteOf(c.ChangedAt), c.Operation, c.TableName, c.RecordID, orNone(strValue(c.Actor)),
		}
	}
	columnsWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tCOLUMNS")
	for i, c := range changes {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(changedColumns(c), columnsWidth))...)
	}
	_ = tw.Flush()
}

// changedColumns names the columns an update touched, sorted. An insert or a
// delete carries every recorded column, so it prints their count. --json
// carries the values.
func changedColumns(c api.RecordChange) string {
	if c.Operation != "update" {
		return fmt.Sprintf("all %d", len(c.Changes))
	}
	columns := make([]string, 0, len(c.Changes))
	for column := range c.Changes {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	return strings.Join(columns, ", ")
}
