package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// A caller names a field by the flag that sets it, and the field's own name
// still works. Both spellings empty one field once.
func TestResolveClears_TakesTheFlagAndTheFieldName(t *testing.T) {
	f := pflag.NewFlagSet("test", pflag.ContinueOnError)
	got, err := resolveClears(f, "recipes edit", recipeClearable, []string{"cook-time", "cook_time_minutes", "meal-type"})
	if err != nil {
		t.Fatalf("resolveClears: %v", err)
	}
	want := []string{"cook_time_minutes", "meal_type"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// The API ignores a key it does not know, so an unknown name sent on would
// report success and empty nothing. Each edit verb refuses it as a usage error
// before reaching the network.
func TestClear_AnUnknownFieldIsRefusedOnEveryEditVerb(t *testing.T) {
	for _, args := range [][]string{
		{"strains", "edit", "12", "--clear", "nonesuch"},
		{"recipes", "edit", "2", "--clear", "prep_time"},
		{"cooking-techniques", "edit", "3", "--clear", "name"},
	} {
		t.Run(args[0], func(t *testing.T) {
			unreachableAPI(t)
			if code := runTree(t, args...); code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
		})
	}
}

func TestClearable_EveryFlagIsOneTheVerbRegisters(t *testing.T) {
	verbs := map[string][]clearableField{
		"strains":            strainClearable,
		"recipes":            recipeClearable,
		"cooking-techniques": cookingTechniqueClearable,
		"autotasks":          autotaskClearable,
		"autofun":            autofunClearable,
		"durations":          durationClearable,
		"money-wasted":       moneyWastedClearable,
		"coffee shops":       coffeeShopClearable,
		"coffee beans":       coffeeBeanClearable,
	}
	for resource, clearable := range verbs {
		edit := findCommand(t, append(strings.Fields(resource), "edit")...)
		for _, c := range clearable {
			if edit.Flags().Lookup(c.flag) == nil {
				t.Errorf("--clear %s names --%s, which %s edit does not register", c.field, c.flag, resource)
			}
		}
	}
}
