package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// clearableField is one field an edit verb's `--clear` can empty: the flag
// that sets the field, and the key the API names it by.
type clearableField struct {
	flag  string
	field string
}

// clearFlagUsage is the help line of `--clear` on every edit verb that takes it.
const clearFlagUsage = "Empty a field, named by its flag, e.g. --clear rating (repeatable)"

// resolveClears turns each `--clear` argument into the API field it empties,
// sorted and named once.
//
// An argument is the flag's own spelling, as `--clear cook-time`, or the
// field's underscored name, as `--clear cook_time_minutes`. A caller learns a
// field from the flag that sets it, so the flag's spelling is the one each
// verb takes and the one a refusal lists. A field the verb cannot empty is
// refused here rather than sent, because the API ignores a key it does not
// know and the edit would report success having emptied nothing.
//
// Clearing a field while its flag carries a value is refused too: the two ask
// for opposite things, and neither reading is visible on screen.
func resolveClears(f *pflag.FlagSet, verb string, clearable []clearableField, names []string) ([]string, error) {
	byName := make(map[string]clearableField, 2*len(clearable))
	for _, c := range clearable {
		byName[c.flag] = c
		byName[c.field] = c
	}

	clearing := map[string]bool{}
	for _, name := range names {
		c, known := byName[strings.TrimSpace(name)]
		if !known {
			return nil, fmt.Errorf("--clear %s names no field %s can empty — pass one of: %s", name, verb, clearableFlagList(clearable))
		}
		if readFlagIntent(f, c.flag) == flagCarriesValues {
			return nil, fmt.Errorf("--clear %s and --%s both given — pass one", name, c.flag)
		}
		clearing[c.field] = true
	}

	fields := make([]string, 0, len(clearing))
	for field := range clearing {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	return fields, nil
}

// clearableFlagList names the fields a verb can empty by their flags, sorted.
func clearableFlagList(clearable []clearableField) string {
	flags := make([]string, 0, len(clearable))
	for _, c := range clearable {
		flags = append(flags, c.flag)
	}
	sort.Strings(flags)
	return strings.Join(flags, ", ")
}

// resolveEditClears resolves everything an edit empties: the fields --clear
// names, and each clearable field whose flag was passed an empty value. An
// empty value on any other flag of the verb is refused, so no edit keeps its
// own copy of which columns hold no null. pflag refuses "" for a number, so
// --clear is what reaches a numeric field.
func resolveEditClears(cmd *cobra.Command, verb string, clearable []clearableField, explicit []string) ([]string, error) {
	f := cmd.Flags()
	isClearable := make(map[string]bool, len(clearable))
	for _, c := range clearable {
		isClearable[c.flag] = true
	}
	var refused error
	cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
		if refused != nil || flag.Name == "clear" || isClearable[flag.Name] {
			return
		}
		if readFlagIntent(f, flag.Name) == flagClears {
			refused = fmt.Errorf("--%s cannot be emptied", flag.Name)
		}
	})
	if refused != nil {
		return nil, refused
	}
	named, err := resolveClears(f, verb, clearable, explicit)
	if err != nil {
		return nil, err
	}
	clearing := map[string]bool{}
	for _, field := range named {
		clearing[field] = true
	}
	for _, c := range clearable {
		if readFlagIntent(f, c.flag) == flagClears {
			clearing[c.field] = true
		}
	}
	fields := make([]string, 0, len(clearing))
	for field := range clearing {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	return fields, nil
}
