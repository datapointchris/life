package cli

import (
	"fmt"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/pflag"
)

// validateDateFlags refuses any of names that was passed a value that is not YYYY-MM-DD.
func validateDateFlags(f *pflag.FlagSet, names ...string) error {
	for _, name := range names {
		if readFlagIntent(f, name) != flagCarriesValues {
			continue
		}
		value, _ := f.GetString(name)
		if err := validateDate(value); err != nil {
			return goclikit.UsageError(fmt.Errorf("--%s: %w", name, err))
		}
	}
	return nil
}
