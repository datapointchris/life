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

func newCoffeeCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "coffee",
		Short: "Coffee shops visited and beans bought",
		Long:  "Shops you have been to and beans you have bought, each with a rating and notes.",
		Example: "  life coffee shops list --city Denver\n" +
			"  life coffee beans create --name \"Ethiopia Guji\" --roast-level light\n" +
			"  life coffee beans vocabulary",
	})
	goclikit.WithRecoveryHints(cmd,
		"List every shop: life coffee shops list",
		"List every bean: life coffee beans list",
	)
	cmd.AddGroup(
		&cobra.Group{ID: groupCoffeeShops, Title: "Shop commands:"},
		&cobra.Group{ID: groupCoffeeBeans, Title: "Bean commands:"},
	)
	cmd.AddCommand(inGroup(groupCoffeeShops, newCoffeeShopsCommand())...)
	cmd.AddCommand(inGroup(groupCoffeeBeans, newCoffeeBeansCommand())...)
	return cmd
}

func newCoffeeShopsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:     "shops",
		Short:   "List, inspect, and manage coffee shops",
		Example: "  life coffee shops list\n  life coffee shops show 2",
	})
	goclikit.WithRecoveryHints(cmd, "List every shop: life coffee shops list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading, newCoffeeShopsListCommand(), newCoffeeShopsShowCommand())...)
	cmd.AddCommand(inGroup(groupChanging,
		newCoffeeShopsCreateCommand(), newCoffeeShopsEditCommand(), newCoffeeShopsDeleteCommand(),
	)...)
	return cmd
}

func newCoffeeShopsListCommand() *cobra.Command {
	var (
		city   string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List shops by name",
		Example: "  life coffee shops list\n  life coffee shops list --city Denver --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			shops, err := client.ListCoffeeShops(cmd.Context(), city)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), shops)
			}
			printCoffeeShopsTable(cmd.OutOrStdout(), shops)
			return nil
		},
	}
	cmd.Flags().StringVar(&city, "city", "", "Only shops in this city")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the shops as JSON to stdout")
	return cmd
}

func newCoffeeShopsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <shop-id>",
		Short:   "Show one shop",
		Example: "  life coffee shops show 2",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("shop id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			shop, err := client.GetCoffeeShop(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), shop)
			}
			printCoffeeShopDetail(cmd.OutOrStdout(), shop)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the shop as JSON to stdout")
	return cmd
}

type coffeeShopFlagVars struct {
	name, address, city, state, country, mapsURL, website, notes, review, visited string
	rating                                                                        float64
}

// coffeeShopClearable is every field `coffee shops edit --clear` can empty.
var coffeeShopClearable = []clearableField{
	{"address", "address"},
	{"city", "city"},
	{"state", "state"},
	{"country", "country"},
	{"maps-url", "google_maps_url"},
	{"website", "website"},
	{"rating", "rating"},
	{"notes", "notes"},
	{"review", "review"},
	{"visited", "date_visited"},
}

func addCoffeeShopFlags(cmd *cobra.Command, v *coffeeShopFlagVars, nameUsage string) {
	f := cmd.Flags()
	f.StringVar(&v.name, "name", "", nameUsage)
	f.StringVar(&v.address, "address", "", "Street address")
	f.StringVar(&v.city, "city", "", "City")
	f.StringVar(&v.state, "state", "", "State or region")
	f.StringVar(&v.country, "country", "", "Country")
	f.StringVar(&v.mapsURL, "maps-url", "", "Google Maps link")
	f.StringVar(&v.website, "website", "", "Website")
	f.Float64Var(&v.rating, "rating", 0, "Rating")
	f.StringVar(&v.notes, "notes", "", "Notes")
	f.StringVar(&v.review, "review", "", "Review")
	f.StringVar(&v.visited, "visited", "", "Day visited, YYYY-MM-DD")
}

func (v *coffeeShopFlagVars) input(f *pflag.FlagSet) api.CoffeeShopInput {
	return api.CoffeeShopInput{
		Name: valuedStrFlag(f, "name", &v.name), Address: valuedStrFlag(f, "address", &v.address),
		City: valuedStrFlag(f, "city", &v.city), State: valuedStrFlag(f, "state", &v.state),
		Country: valuedStrFlag(f, "country", &v.country), GoogleMapsURL: valuedStrFlag(f, "maps-url", &v.mapsURL),
		Website: valuedStrFlag(f, "website", &v.website), Rating: floatFlag(f, "rating", &v.rating),
		Notes: valuedStrFlag(f, "notes", &v.notes), Review: valuedStrFlag(f, "review", &v.review),
		DateVisited: valuedStrFlag(f, "visited", &v.visited),
	}
}

func newCoffeeShopsCreateCommand() *cobra.Command {
	var (
		v      coffeeShopFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "create --name <name> [flags]",
		Short:   "Record a coffee shop",
		Example: "  life coffee shops create --name \"Huckleberry\" --city Denver --rating 8",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			if err := requireFlags(cmd, "name"); err != nil {
				return err
			}
			if err := validateDateFlags(f, "visited"); err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			shop, err := client.CreateCoffeeShop(cmd.Context(), v.input(f))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), shop)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created coffee shop %q (id %d)\n", shop.Name, shop.ID)
			return nil
		},
	}
	addCoffeeShopFlags(cmd, &v, "Shop name (required)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created shop as JSON to stdout")
	return cmd
}

func newCoffeeShopsEditCommand() *cobra.Command {
	var (
		v      coffeeShopFlagVars
		clear  []string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "edit <shop-id> [flags]",
		Short: "Change fields on a coffee shop",
		Long: "Update only the fields whose flags you pass. A text flag given \"\" empties its\n" +
			"field, and --clear empties any field, --rating among them.",
		Example: "  life coffee shops edit 2 --rating 9 --visited 2026-12-20\n  life coffee shops edit 2 --clear rating",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("shop id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			clearing, err := resolveEditClears(f, "coffee shops edit", coffeeShopClearable, clear, "name")
			if err != nil {
				return goclikit.UsageError(err)
			}
			if err := validateDateFlags(f, "visited"); err != nil {
				return err
			}
			in := v.input(f)
			if in == (api.CoffeeShopInput{}) && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag or --clear"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			shop, err := client.UpdateCoffeeShop(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), shop)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated coffee shop %q (id %d)\n", shop.Name, shop.ID)
			return nil
		},
	}
	addCoffeeShopFlags(cmd, &v, "New name")
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated shop as JSON to stdout")
	return cmd
}

func newCoffeeShopsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <shop-id>",
		Short:   "Delete a coffee shop; its beans stay, with no shop",
		Example: "  life coffee shops delete 2 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("shop id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			shop, err := client.GetCoffeeShop(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			proceed, err := confirmDeletion(cmd, yes, fmt.Sprintf("Delete coffee shop %q (id %d)?", shop.Name, shop.ID))
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteCoffeeShop(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted coffee shop %q (id %d)\n", shop.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newCoffeeBeansCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:     "beans",
		Short:   "List, inspect, and manage coffee beans",
		Example: "  life coffee beans list --roast-level light\n  life coffee beans vocabulary",
	})
	goclikit.WithRecoveryHints(cmd, "List every bean: life coffee beans list")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading,
		newCoffeeBeansListCommand(), newCoffeeBeansShowCommand(), newCoffeeBeansVocabularyCommand(),
	)...)
	cmd.AddCommand(inGroup(groupChanging,
		newCoffeeBeansCreateCommand(), newCoffeeBeansEditCommand(), newCoffeeBeansDeleteCommand(),
	)...)
	return cmd
}

func newCoffeeBeansListCommand() *cobra.Command {
	var (
		filter api.CoffeeBeanFilter
		shop   int
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List beans by name",
		Example: "  life coffee beans list\n  life coffee beans list --roast-level light --brew-method pour-over",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			filter.CoffeeShopID = intFlag(cmd.Flags(), "shop", &shop)
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			beans, err := client.ListCoffeeBeans(cmd.Context(), filter)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), beans)
			}
			printCoffeeBeansTable(cmd.OutOrStdout(), beans)
			return nil
		},
	}
	cmd.Flags().StringVar(&filter.RoastLevel, "roast-level", "", "Only beans of this roast level")
	cmd.Flags().StringVar(&filter.BrewMethod, "brew-method", "", "Only beans for this brew method")
	cmd.Flags().IntVar(&shop, "shop", 0, "Only beans bought at this shop id")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the beans as JSON to stdout")
	return cmd
}

func newCoffeeBeansShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <bean-id>",
		Short:   "Show one bean",
		Example: "  life coffee beans show 5",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("bean id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			bean, err := client.GetCoffeeBean(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), bean)
			}
			printCoffeeBeanDetail(cmd.OutOrStdout(), bean)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the bean as JSON to stdout")
	return cmd
}

func newCoffeeBeansVocabularyCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "vocabulary",
		Short:   "Print what --roast-level and --brew-method accept",
		Example: "  life coffee beans vocabulary",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			vocabulary, err := client.GetCoffeeBeanVocabulary(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), vocabulary)
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "roast-level:  %s\n", strings.Join(vocabulary.RoastLevel, ", "))
			_, _ = fmt.Fprintf(out, "brew-method:  %s\n", strings.Join(vocabulary.BrewMethod, ", "))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the vocabulary as JSON to stdout")
	return cmd
}

type coffeeBeanFlagVars struct {
	name, roaster, origin, process, roastLevel, brewMethod, flavorNotes string
	review, notes, purchased, source, purchaseURL                       string
	rating, price                                                       float64
	shop                                                                int
}

// coffeeBeanClearable is every field `coffee beans edit --clear` can empty.
var coffeeBeanClearable = []clearableField{
	{"roaster", "roaster"},
	{"origin", "origin"},
	{"process", "process"},
	{"roast-level", "roast_level"},
	{"brew-method", "brew_method"},
	{"flavor-notes", "flavor_notes"},
	{"rating", "rating"},
	{"review", "review"},
	{"notes", "notes"},
	{"price", "price"},
	{"purchased", "purchase_date"},
	{"shop", "coffee_shop_id"},
	{"source", "purchase_source"},
	{"url", "purchase_url"},
}

// coffeeBeanFormKeys are the flags that beans create asks for when they are left out.
var coffeeBeanFormKeys = []string{"name", "roaster", "origin", "roast-level", "brew-method", "notes"}

func addCoffeeBeanFlags(cmd *cobra.Command, v *coffeeBeanFlagVars, nameUsage string) {
	f := cmd.Flags()
	f.StringVar(&v.name, "name", "", nameUsage)
	f.StringVar(&v.roaster, "roaster", "", "Roaster")
	f.StringVar(&v.origin, "origin", "", "Origin")
	f.StringVar(&v.process, "process", "", "Process, such as washed or natural")
	f.StringVar(&v.roastLevel, "roast-level", "", "Roast level; life coffee beans vocabulary lists them")
	f.StringVar(&v.brewMethod, "brew-method", "", "Brew method; life coffee beans vocabulary lists them")
	f.StringVar(&v.flavorNotes, "flavor-notes", "", "Flavor notes")
	f.Float64Var(&v.rating, "rating", 0, "Rating")
	f.StringVar(&v.review, "review", "", "Review")
	f.StringVar(&v.notes, "notes", "", "Notes")
	f.Float64Var(&v.price, "price", 0, "Price paid")
	f.StringVar(&v.purchased, "purchased", "", "Day bought, YYYY-MM-DD")
	f.IntVar(&v.shop, "shop", 0, "Id of the shop it was bought at")
	f.StringVar(&v.source, "source", "", "Where it was bought, if not a shop")
	f.StringVar(&v.purchaseURL, "url", "", "Link to buy it again")
}

func (v *coffeeBeanFlagVars) input(f *pflag.FlagSet) api.CoffeeBeanInput {
	return api.CoffeeBeanInput{
		Name: valuedStrFlag(f, "name", &v.name), Roaster: valuedStrFlag(f, "roaster", &v.roaster),
		Origin: valuedStrFlag(f, "origin", &v.origin), Process: valuedStrFlag(f, "process", &v.process),
		RoastLevel: valuedStrFlag(f, "roast-level", &v.roastLevel), BrewMethod: valuedStrFlag(f, "brew-method", &v.brewMethod),
		FlavorNotes: valuedStrFlag(f, "flavor-notes", &v.flavorNotes), Rating: floatFlag(f, "rating", &v.rating),
		Review: valuedStrFlag(f, "review", &v.review), Notes: valuedStrFlag(f, "notes", &v.notes),
		Price: floatFlag(f, "price", &v.price), PurchaseDate: valuedStrFlag(f, "purchased", &v.purchased),
		CoffeeShopID: intFlag(f, "shop", &v.shop), PurchaseSource: valuedStrFlag(f, "source", &v.source),
		PurchaseURL: valuedStrFlag(f, "url", &v.purchaseURL),
	}
}

// coffeeBeanFields is the record beans create asks for, with the roast levels and brew methods
// read from the server. Every flag in it goes through the same validators.
func coffeeBeanFields(ctx context.Context, client *api.Client) ([]prompt.Field, error) {
	vocabulary, err := client.GetCoffeeBeanVocabulary(ctx)
	if err != nil {
		return nil, err
	}
	return []prompt.Field{
		{Key: "name", Label: "Name"},
		{Key: "roaster", Label: "Roaster", Optional: true},
		{Key: "origin", Label: "Origin", Optional: true},
		{
			Key: "roast-level", Label: "Roast level", Optional: true,
			Choices: vocabulary.RoastLevel, Validate: prompt.OneOf(vocabulary.RoastLevel),
		},
		{
			Key: "brew-method", Label: "Brew method", Optional: true,
			Choices: vocabulary.BrewMethod, Validate: prompt.OneOf(vocabulary.BrewMethod),
		},
		{Key: "notes", Label: "Notes", Optional: true, Multiline: true},
	}, nil
}

// applyCoffeeBeanAnswers writes what the form or the validated flags settled into in, spelled as the server spells it.
func applyCoffeeBeanAnswers(in *api.CoffeeBeanInput, answers prompt.Answers) {
	for key, field := range map[string]**string{
		"name": &in.Name, "roaster": &in.Roaster, "origin": &in.Origin,
		"roast-level": &in.RoastLevel, "brew-method": &in.BrewMethod, "notes": &in.Notes,
	} {
		if answers.Has(key) {
			*field = ptr(answers.Get(key))
		}
	}
}

func newCoffeeBeansCreateCommand() *cobra.Command {
	var (
		v      coffeeBeanFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "create [flags]",
		Short: "Record a bag of coffee beans",
		Long: "Only --name is required. Run it from a terminal with no --name and it asks\n" +
			"for the name, roaster, origin, roast level, brew method and notes, listing the\n" +
			"roast levels and brew methods with Tab cycling them.",
		Example: "  life coffee beans create\n" +
			"  life coffee beans create --name \"Ethiopia Guji\" --roaster Sey --roast-level light --price 24",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			if readFlagIntent(f, "name") == flagClears {
				return goclikit.UsageError(fmt.Errorf("--name cannot be empty — every bean carries one"))
			}
			if !f.Changed("name") && !interactive(cmd) {
				return goclikit.UsageError(fmt.Errorf("--name required — pass it, or run from a terminal to be asked"))
			}
			if err := validateDateFlags(f, "purchased"); err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			fields, err := coffeeBeanFields(cmd.Context(), client)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			answers := flagAnswers(cmd, coffeeBeanFormKeys...)
			if err := validateAnswers(answers, fields); err != nil {
				return goclikit.UsageError(err)
			}
			if !answers.Has("name") {
				asked, err := runForm(cmd, prompt.Form{
					Intro:  "Recording coffee beans. Ctrl-C to abandon them.",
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
			in := v.input(f)
			applyCoffeeBeanAnswers(&in, answers)
			bean, err := client.CreateCoffeeBean(cmd.Context(), in)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), bean)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created coffee bean %q (id %d)\n", bean.Name, bean.ID)
			return nil
		},
	}
	addCoffeeBeanFlags(cmd, &v, "Bean name (asked for when omitted)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created bean as JSON to stdout")
	return cmd
}

func newCoffeeBeansEditCommand() *cobra.Command {
	var (
		v      coffeeBeanFlagVars
		clear  []string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "edit <bean-id> [flags]",
		Short: "Change fields on a coffee bean",
		Long: "Update only the fields whose flags you pass. A text flag given \"\" empties its\n" +
			"field, and --clear empties any field, --rating, --price and --shop among them.",
		Example: "  life coffee beans edit 5 --rating 9 --brew-method espresso\n  life coffee beans edit 5 --clear shop",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("bean id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			clearing, err := resolveEditClears(f, "coffee beans edit", coffeeBeanClearable, clear, "name")
			if err != nil {
				return goclikit.UsageError(err)
			}
			if err := validateDateFlags(f, "purchased"); err != nil {
				return err
			}
			in := v.input(f)
			if in == (api.CoffeeBeanInput{}) && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag or --clear"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			if in.RoastLevel != nil || in.BrewMethod != nil {
				fields, err := coffeeBeanFields(cmd.Context(), client)
				if err != nil {
					return handleArgumentAPIError(err)
				}
				answers := flagAnswers(cmd, "roast-level", "brew-method")
				if err := validateAnswers(answers, fields); err != nil {
					return goclikit.UsageError(err)
				}
				applyCoffeeBeanAnswers(&in, answers)
			}
			bean, err := client.UpdateCoffeeBean(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleArgumentAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), bean)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated coffee bean %q (id %d)\n", bean.Name, bean.ID)
			return nil
		},
	}
	addCoffeeBeanFlags(cmd, &v, "New name")
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated bean as JSON to stdout")
	return cmd
}

func newCoffeeBeansDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <bean-id>",
		Short:   "Delete a coffee bean",
		Example: "  life coffee beans delete 5 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("bean id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			bean, err := client.GetCoffeeBean(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			proceed, err := confirmDeletion(cmd, yes, fmt.Sprintf("Delete coffee bean %q (id %d)?", bean.Name, bean.ID))
			if err != nil || !proceed {
				return err
			}
			if err := client.DeleteCoffeeBean(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted coffee bean %q (id %d)\n", bean.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func ratingText(rating *float64) string {
	if rating == nil {
		return "-"
	}
	return strconv.FormatFloat(*rating, 'f', -1, 64)
}

func printCoffeeShopsTable(out io.Writer, shops []api.CoffeeShop) {
	if len(shops) == 0 {
		_, _ = fmt.Fprintln(out, "No coffee shops.")
		return
	}
	header := []string{"ID", "RATING", "CITY", "VISITED"}
	rows := make([][]string, len(shops))
	for i, s := range shops {
		rows[i] = []string{strconv.Itoa(s.ID), ratingText(s.Rating), orNone(strValue(s.City)), orNone(strValue(s.DateVisited))}
	}
	nameWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME")
	for i, s := range shops {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(s.Name, nameWidth))...)
	}
	_ = tw.Flush()
}

func printCoffeeShopDetail(out io.Writer, s api.CoffeeShop) {
	_, _ = fmt.Fprintf(out, "%s\n", s.Name)
	_, _ = fmt.Fprintf(out, "  id:       %d\n", s.ID)
	_, _ = fmt.Fprintf(out, "  rating:   %s\n", ratingText(s.Rating))
	for _, line := range []struct{ label, value string }{
		{"address", strValue(s.Address)},
		{"city", strValue(s.City)},
		{"state", strValue(s.State)},
		{"country", strValue(s.Country)},
		{"maps", strValue(s.GoogleMapsURL)},
		{"website", strValue(s.Website)},
		{"visited", strValue(s.DateVisited)},
		{"review", strValue(s.Review)},
		{"notes", strValue(s.Notes)},
	} {
		if line.value != "" {
			_, _ = fmt.Fprintf(out, "  %-9s %s\n", line.label+":", line.value)
		}
	}
}

func printCoffeeBeansTable(out io.Writer, beans []api.CoffeeBean) {
	if len(beans) == 0 {
		_, _ = fmt.Fprintln(out, "No coffee beans.")
		return
	}
	header := []string{"ID", "RATING", "ROAST", "ROASTER"}
	rows := make([][]string, len(beans))
	for i, b := range beans {
		rows[i] = []string{strconv.Itoa(b.ID), ratingText(b.Rating), orNone(strValue(b.RoastLevel)), orNone(strValue(b.Roaster))}
	}
	nameWidth := max(listWidth()-leadingWidth(header, rows), minFreeTextWidth)
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tNAME")
	for i, b := range beans {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(b.Name, nameWidth))...)
	}
	_ = tw.Flush()
}

func printCoffeeBeanDetail(out io.Writer, b api.CoffeeBean) {
	_, _ = fmt.Fprintf(out, "%s\n", b.Name)
	_, _ = fmt.Fprintf(out, "  id:           %d\n", b.ID)
	_, _ = fmt.Fprintf(out, "  rating:       %s\n", ratingText(b.Rating))
	price := ""
	if b.Price != nil {
		price = money(*b.Price)
	}
	shop := ""
	if b.CoffeeShopID != nil {
		shop = strconv.Itoa(*b.CoffeeShopID)
	}
	for _, line := range []struct{ label, value string }{
		{"roaster", strValue(b.Roaster)},
		{"origin", strValue(b.Origin)},
		{"process", strValue(b.Process)},
		{"roast level", strValue(b.RoastLevel)},
		{"brew method", strValue(b.BrewMethod)},
		{"flavor notes", strValue(b.FlavorNotes)},
		{"price", price},
		{"purchased", strValue(b.PurchaseDate)},
		{"shop id", shop},
		{"source", strValue(b.PurchaseSource)},
		{"url", strValue(b.PurchaseURL)},
		{"review", strValue(b.Review)},
		{"notes", strValue(b.Notes)},
	} {
		if line.value != "" {
			_, _ = fmt.Fprintf(out, "  %-13s %s\n", line.label+":", line.value)
		}
	}
}
