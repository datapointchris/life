package cli

import (
	"errors"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"
)

// The reading list lives in the content library. This command stays one
// release to say so, then goes.
const readingListMoved = "the reading list moved to the content library: " +
	"read it with `content-library lists show articles`, and save a link with `ingestion push <url> --to articles`"

func newArticlesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "articles",
		Short: "Moved to the content library: content-library lists show articles",
		Long: "The reading list moved to the content library.\n" +
			"Read it with `content-library lists show articles`, and save a link with\n" +
			"`ingestion push <url> --to articles`.",
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return goclikit.UsageError(errors.New(readingListMoved))
		},
	}
}
