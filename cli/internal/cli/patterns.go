package cli

import (
	"errors"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"
)

// The patterns live in the content library. This command stays one release
// to say so, then goes.
const patternsMoved = "the patterns moved to the content library: " +
	"read them with `content-library lists show patterns`, and capture a new one in the capture window " +
	"(`ingestion captures open`) under the label pattern"

func newPatternsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "patterns",
		Short: "Moved to the content library: content-library lists show patterns",
		Long: "The patterns moved to the content library.\n" +
			"Read them with `content-library lists show patterns`, and capture a new one in\n" +
			"the capture window (`ingestion captures open`) under the label pattern.",
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return goclikit.UsageError(errors.New(patternsMoved))
		},
	}
}
