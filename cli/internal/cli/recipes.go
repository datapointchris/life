package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

func newRecipesCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "recipes",
		Short: "List, inspect, search, cook, and AI-import recipes",
		Long: "Your recipe catalog: what you can cook, what you have cooked, and what you\n" +
			"could make from the ingredients on hand. The ai- verbs propose candidates\n" +
			"for review and never save on their own.",
		Example: "  life recipes search oatmeal                        find a recipe by name, instructions or tag\n" +
			"  life recipes search --ingredients \"chicken,lemon\"  what you could make from what is on hand\n" +
			"  life recipes made 2                                record that you cooked recipe 2",
	})
	goclikit.WithRecoveryHints(cmd,
		"Search recipes by name, instructions, or tags: life recipes search <query>",
		"See every value --cuisine, --meal-type and --difficulty accept: life recipes vocabulary",
	)
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading,
		newRecipesListCommand(),
		newRecipesShowCommand(),
		newRecipesSearchCommand(),
		newRecipesVocabularyCommand(),
		newRecipesAISuggestCommand(),
		newRecipesAIImportCommand(),
	)...)
	cmd.AddCommand(inGroup(groupChanging,
		newRecipesCreateCommand(),
		newRecipesEditCommand(),
		newRecipesDeleteCommand(),
		newRecipesMadeCommand(),
		newRecipesAISaveCommand(),
		newRecipesAISaveImportCommand(),
	)...)
	return cmd
}

func newRecipesListCommand() *cobra.Command {
	var (
		cuisine      string
		mealType     string
		difficulty   string
		ratingMin    int
		maxTotalTime int
		asJSON       bool
		limit        int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List recipes",
		Long: "List recipes ordered by name, optionally filtered.\n" +
			"\n" +
			"--limit caps what the filters left, so it takes the first names of the\n" +
			"narrowed set rather than filtering a capped slice.",
		Example: "  life recipes list\n" +
			"  life recipes list --limit 10\n" +
			"  life recipes list --cuisine italian --rating-min 4 --max-total-time 45",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			return runRecipeList(cmd, asJSON, func(c *api.Client) ([]api.Recipe, error) {
				return c.ListRecipes(cmd.Context(),
					strFlag(f, "cuisine", &cuisine), strFlag(f, "meal-type", &mealType), strFlag(f, "difficulty", &difficulty),
					intFlag(f, "rating-min", &ratingMin), intFlag(f, "max-total-time", &maxTotalTime), limitFlag(cmd))
			})
		},
	}
	cmd.Flags().StringVar(&cuisine, "cuisine", "", "Filter by cuisine (see: life recipes vocabulary)")
	cmd.Flags().StringVar(&mealType, "meal-type", "", "Filter by meal type (see: life recipes vocabulary)")
	cmd.Flags().StringVar(&difficulty, "difficulty", "", "Filter by difficulty (see: life recipes vocabulary)")
	cmd.Flags().IntVar(&ratingMin, "rating-min", 0, "Minimum rating (1-5)")
	cmd.Flags().IntVar(&maxTotalTime, "max-total-time", 0, "Maximum total time in minutes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output recipes as JSON to stdout")
	addLimitFlag(cmd, &limit)
	return cmd
}

func newRecipesShowCommand() *cobra.Command {
	var (
		servings int
		asJSON   bool
	)
	cmd := &cobra.Command{
		Use:     "show <recipe-id>",
		Short:   "Show a single recipe with ingredients",
		Long:    "Pass --servings to scale each ingredient (scaled_quantity in the output).",
		Example: "  life recipes show 2\n  life recipes show 2 --servings 12",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("recipe id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			recipe, err := client.GetRecipe(cmd.Context(), id, intFlag(cmd.Flags(), "servings", &servings))
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), recipe)
			}
			printRecipeDetail(cmd.OutOrStdout(), recipe)
			return nil
		},
	}
	cmd.Flags().IntVar(&servings, "servings", 0, "Scale ingredient quantities to this serving count")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the recipe as JSON to stdout")
	return cmd
}

func newRecipesSearchCommand() *cobra.Command {
	var (
		ingredients string
		match       string
		asJSON      bool
	)
	cmd := &cobra.Command{
		Use:   "search [<query>] [--ingredients <list>]",
		Short: "Find recipes by name, instructions or tags, or by the ingredients you have",
		Long: "A query matches a recipe's name, instructions and tags. Comma- or\n" +
			"whitespace-separated terms are matched independently (OR).\n" +
			"\n" +
			"--ingredients takes a comma-separated list of what you have and ranks recipes\n" +
			"by how many of those ingredients they contain, showing the count matched.\n" +
			"--match any (the default) ranks by that count; --match all keeps only the\n" +
			"recipes containing every one.\n" +
			"\n" +
			"Pass a query or --ingredients, not both: the two are separate searches.",
		Example: "  # a recipe by name, instructions or tag\n  life recipes search oatmeal\n\n" +
			"  # what you could make from what is on hand, best match first\n" +
			"  life recipes search --ingredients \"chicken,lemon\"\n\n" +
			"  # only the recipes that use every one\n" +
			"  life recipes search --ingredients \"oats,milk\" --match all",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			byIngredients := f.Changed("ingredients")
			switch {
			case len(args) == 0 && !byIngredients:
				return goclikit.UsageError(fmt.Errorf(
					"nothing to search for — pass a query, as in life recipes search oatmeal, " +
						"or what you have, as in life recipes search --ingredients \"chicken,lemon\""))
			case len(args) == 1 && byIngredients:
				return goclikit.UsageError(fmt.Errorf(
					"a query and --ingredients are separate searches — pass one: " +
						"life recipes search <query>, or life recipes search --ingredients <list>"))
			case f.Changed("match") && !byIngredients:
				return goclikit.UsageError(fmt.Errorf("--match ranks an --ingredients search — pass --ingredients with it"))
			case match != "any" && match != "all":
				return goclikit.UsageError(fmt.Errorf("--match must be 'any' or 'all'"))
			}
			if !byIngredients {
				return runRecipeList(cmd, asJSON, func(c *api.Client) ([]api.Recipe, error) {
					return c.SearchRecipes(cmd.Context(), args[0])
				})
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			results, err := client.SearchRecipesByIngredients(cmd.Context(), ingredients, match)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), results)
			}
			printIngredientSearchTable(cmd.OutOrStdout(), results, match)
			return nil
		},
	}
	cmd.Flags().StringVar(&ingredients, "ingredients", "", "Comma-separated ingredients you have; ranks recipes by how many they contain")
	cmd.Flags().StringVar(&match, "match", "any", "With --ingredients: any (rank by how many match) or all (require every one)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output results as JSON to stdout")
	return cmd
}

func newRecipesCreateCommand() *cobra.Command {
	var (
		name            string
		instructions    string
		ingredientsJSON string
		description     string
		sourceURL       string
		sourceName      string
		prepTime        int
		cookTime        int
		totalTime       int
		servings        int
		difficulty      string
		cuisine         string
		mealType        string
		tags            []string
		notes           string
		rating          int
		asJSON          bool
	)
	cmd := &cobra.Command{
		Use:   "create --name <name> --instructions <text> [flags]",
		Short: "Create a recipe",
		Long: "Create a recipe. --name and --instructions are required. --ingredients-json\n" +
			"is a JSON array of {quantity,unit,item,prep_note,is_optional,ingredient_group}.",
		Example: "  life recipes create --name \"Chimichurri\" --instructions \"Blend all.\" \\\n" +
			"    --ingredients-json '[{\"quantity\":1,\"unit\":\"cup\",\"item\":\"parsley\"}]' --cuisine argentine",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			if err := requireFlags(cmd, "name", "instructions"); err != nil {
				return err
			}
			ingredients, err := parseIngredientsJSON(ingredientsJSON)
			if err != nil {
				return err
			}
			in := api.RecipeCreateInput{
				Name:         name,
				Instructions: instructions,
				Ingredients:  ingredients,
				Servings:     servings,
			}
			in.Description = strFlag(f, "description", &description)
			in.SourceURL = strFlag(f, "source-url", &sourceURL)
			in.SourceName = strFlag(f, "source-name", &sourceName)
			in.PrepTimeMinutes = intFlag(f, "prep-time", &prepTime)
			in.CookTimeMinutes = intFlag(f, "cook-time", &cookTime)
			in.TotalTimeMinutes = intFlag(f, "total-time", &totalTime)
			in.Difficulty = strFlag(f, "difficulty", &difficulty)
			in.Cuisine = strFlag(f, "cuisine", &cuisine)
			in.MealType = strFlag(f, "meal-type", &mealType)
			if f.Changed("tag") {
				in.Tags = tags
			}
			in.Notes = strFlag(f, "notes", &notes)
			in.Rating = intFlag(f, "rating", &rating)

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			recipe, err := client.CreateRecipe(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), recipe)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created recipe %q (id %d)\n", recipe.Name, recipe.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Recipe name (required)")
	cmd.Flags().StringVar(&instructions, "instructions", "", "Instructions, in markdown (required)")
	cmd.Flags().StringVar(&ingredientsJSON, "ingredients-json", "", "JSON array of ingredient objects")
	cmd.Flags().IntVar(&servings, "servings", 4, "Number of servings")
	addRecipeScalarFlags(cmd, &description, &sourceURL, &sourceName, &prepTime, &cookTime, &totalTime, &difficulty, &cuisine, &mealType, &tags, &notes, &rating)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created recipe as JSON to stdout")
	return cmd
}

func newRecipesEditCommand() *cobra.Command {
	var (
		name            string
		instructions    string
		ingredientsJSON string
		description     string
		sourceURL       string
		sourceName      string
		prepTime        int
		cookTime        int
		totalTime       int
		servings        int
		difficulty      string
		cuisine         string
		mealType        string
		tags            []string
		notes           string
		rating          int
		clear           []string
		asJSON          bool
	)
	cmd := &cobra.Command{
		Use:   "edit <recipe-id> [flags]",
		Short: "Change fields on an existing recipe",
		Long: "Update only the fields whose flags you pass. --ingredients-json replaces the\n" +
			"whole ingredient list. --clear <field> sets a field to null (repeatable) —\n" +
			"use it for numeric fields an empty string cannot clear. It takes the\n" +
			"field's flag, as --clear cook-time.",
		Example: "  life recipes edit 2 --rating 5\n  life recipes edit 2 --clear cuisine --clear cook-time",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("recipe id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			clearing, err := resolveClears(f, "recipes edit", recipeClearable, clear)
			if err != nil {
				return goclikit.UsageError(err)
			}
			in := api.RecipeUpdateInput{}
			in.Name = strFlag(f, "name", &name)
			in.Instructions = strFlag(f, "instructions", &instructions)
			in.Description = strFlag(f, "description", &description)
			in.SourceURL = strFlag(f, "source-url", &sourceURL)
			in.SourceName = strFlag(f, "source-name", &sourceName)
			in.PrepTimeMinutes = intFlag(f, "prep-time", &prepTime)
			in.CookTimeMinutes = intFlag(f, "cook-time", &cookTime)
			in.TotalTimeMinutes = intFlag(f, "total-time", &totalTime)
			in.Servings = intFlag(f, "servings", &servings)
			in.Difficulty = strFlag(f, "difficulty", &difficulty)
			in.Cuisine = strFlag(f, "cuisine", &cuisine)
			in.MealType = strFlag(f, "meal-type", &mealType)
			if f.Changed("tag") {
				in.Tags = tags
			}
			in.Notes = strFlag(f, "notes", &notes)
			in.Rating = intFlag(f, "rating", &rating)
			if f.Changed("ingredients-json") {
				ingredients, err := parseIngredientsJSON(ingredientsJSON)
				if err != nil {
					return err
				}
				in.Ingredients = &ingredients
			}

			if isEmptyRecipeUpdate(in) && len(clearing) == 0 {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag or --clear"))
			}

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			recipe, err := client.UpdateRecipe(cmd.Context(), id, in, clearing)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), recipe)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated recipe %q (id %d)\n", recipe.Name, recipe.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Recipe name")
	cmd.Flags().StringVar(&instructions, "instructions", "", "Instructions (markdown)")
	cmd.Flags().StringVar(&ingredientsJSON, "ingredients-json", "", "JSON array of ingredient objects (replaces the list)")
	cmd.Flags().IntVar(&servings, "servings", 0, "Number of servings")
	cmd.Flags().StringArrayVar(&clear, "clear", nil, clearFlagUsage)
	addRecipeScalarFlags(cmd, &description, &sourceURL, &sourceName, &prepTime, &cookTime, &totalTime, &difficulty, &cuisine, &mealType, &tags, &notes, &rating)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated recipe as JSON to stdout")
	return cmd
}

func newRecipesDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <recipe-id>",
		Short:   "Delete a recipe",
		Example: "  life recipes delete 2 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("recipe id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			recipe, err := client.GetRecipe(cmd.Context(), id, nil)
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				ok, err := confirm(cmd,
					fmt.Sprintf("Delete recipe %q (id %d)?", recipe.Name, recipe.ID))
				if err != nil {
					return err
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteRecipe(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted recipe %q (id %d)\n", recipe.Name, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newRecipesMadeCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "made <recipe-id>",
		Short:   "Mark a recipe made (bump times-made, stamp now)",
		Example: "  life recipes made 2",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("recipe id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			recipe, err := client.MarkRecipeMade(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), recipe)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Marked %q made (id %d, %d× total)\n", recipe.Name, recipe.ID, recipe.TimesMade)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated recipe as JSON to stdout")
	return cmd
}

func newRecipesAISuggestCommand() *cobra.Command {
	var (
		have   []string
		want   string
		count  int
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "ai-suggest --have <ingredient> [flags]",
		Short: "Ask Claude for recipe candidates from ingredients you have",
		Long: "Server-side Claude (with web search) returns candidates WITHOUT saving. Feed a\n" +
			"candidate object to `life recipes ai-save --candidate-json <json>` to persist.\n" +
			"Slow (30-60s). Use --json to capture candidates for piping to ai-save.",
		Example: "  life recipes ai-suggest --have chicken --have lemon --want \"quick weeknight dinner\"",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if len(have) == 0 {
				return goclikit.UsageError(fmt.Errorf("--have is required (repeatable)"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			resp, err := client.AISuggestRecipes(cmd.Context(), have, strFlag(cmd.Flags(), "want", &want), count)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), resp)
			}
			printCandidates(cmd.OutOrStdout(), resp.Candidates)
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&have, "have", nil, "Ingredient on hand (repeatable)")
	cmd.Flags().StringVar(&want, "want", "", "Free-form description of the dish you want")
	cmd.Flags().IntVar(&count, "count", 3, "Number of candidates to return")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the full suggestion response as JSON to stdout")
	return cmd
}

func newRecipesAISaveCommand() *cobra.Command {
	var (
		candidateJSON string
		asJSON        bool
	)
	cmd := &cobra.Command{
		Use:     "ai-save --candidate-json <json>",
		Short:   "Persist an AI recipe candidate",
		Long:    "Save a candidate object (one element from `ai-suggest`) to the recipe catalog.",
		Example: "  life recipes ai-save --candidate-json-file candidate.json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			candidate, err := validJSONFlag("--candidate-json", candidateJSON)
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			recipe, err := client.AISaveRecipe(cmd.Context(), candidate)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), recipe)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Saved recipe %q (id %d)\n", recipe.Name, recipe.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&candidateJSON, "candidate-json", "", "Candidate object JSON (from ai-suggest)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the saved recipe as JSON to stdout")
	return cmd
}

func newRecipesAIImportCommand() *cobra.Command {
	var (
		hint   string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "ai-import <url>",
		Short: "Classify a URL into recipe/technique candidate(s)",
		Long: "Fetch and classify a YouTube or article URL, returning candidate(s) WITHOUT\n" +
			"saving. Feed the candidate to `life recipes ai-save-import`. --hint forces a\n" +
			"kind: auto (default), recipe, technique, or both.",
		Example: "  life recipes ai-import https://youtu.be/xyz --hint both --json",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if hint != "auto" && hint != "recipe" && hint != "technique" && hint != "both" {
				return goclikit.UsageError(fmt.Errorf("--hint must be auto, recipe, technique, or both"))
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			resp, err := client.AIImportFromURL(cmd.Context(), args[0], hint)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), resp)
			}
			printImportCandidate(cmd.OutOrStdout(), resp.Candidate)
			return nil
		},
	}
	cmd.Flags().StringVar(&hint, "hint", "auto", "Classification hint: auto, recipe, technique, or both")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the import response as JSON to stdout")
	return cmd
}

func newRecipesAISaveImportCommand() *cobra.Command {
	var (
		candidateJSON string
		asJSON        bool
	)
	cmd := &cobra.Command{
		Use:   "ai-save-import --candidate-json <json>",
		Short: "Persist a reviewed URL-import candidate",
		Long: "Save the candidate returned by `ai-import` (recipe and/or technique). For\n" +
			"kind=both, the technique_mention is appended to the recipe's notes.",
		Example: "  life recipes ai-save-import --candidate-json-file candidate.json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			candidate, err := validJSONFlag("--candidate-json", candidateJSON)
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			result, err := client.AISaveURLImport(cmd.Context(), candidate)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), result)
			}
			if result.Recipe != nil {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Saved recipe %q (id %d)\n", result.Recipe.Name, result.Recipe.ID)
			}
			if result.Technique != nil {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Saved technique %q (id %d)\n", result.Technique.Name, result.Technique.ID)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&candidateJSON, "candidate-json", "", "Candidate object JSON (from ai-import)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the save result as JSON to stdout")
	return cmd
}

func newRecipesVocabularyCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "vocabulary",
		Short: "Show every value a recipe's cuisine, meal type and difficulty accept",
		Long: "The values --cuisine, --meal-type and --difficulty accept, read from the\n" +
			"server's lookup tables. Difficulty is listed easiest first.",
		Example: "  life recipes vocabulary\n  life recipes vocabulary --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			vocabulary, err := client.GetRecipeVocabulary(cmd.Context())
			if err != nil {
				return handleArgumentAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), vocabulary)
			}
			printRecipeVocabulary(cmd.OutOrStdout(), vocabulary)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the vocabulary as JSON to stdout")
	return cmd
}

func printRecipeVocabulary(out io.Writer, v api.RecipeVocabulary) {
	sections := []struct {
		label  string
		values []string
	}{
		{"cuisine", v.Cuisine},
		{"meal_type", v.MealType},
		{"difficulty", v.Difficulty},
	}
	for i, section := range sections {
		if i > 0 {
			_, _ = fmt.Fprintln(out)
		}
		_, _ = fmt.Fprintf(out, "%s\n", strings.ToUpper(section.label))
		for _, value := range section.values {
			_, _ = fmt.Fprintf(out, "  %s\n", value)
		}
	}
}

// addRecipeScalarFlags registers the create/edit scalar flags shared by both so
// they stay in lockstep.
// recipeClearable is every field `recipes edit --clear` can empty. Name,
// instructions and servings are absent, because every recipe carries them.
var recipeClearable = []clearableField{
	{"description", "description"},
	{"source-url", "source_url"},
	{"source-name", "source_name"},
	{"prep-time", "prep_time_minutes"},
	{"cook-time", "cook_time_minutes"},
	{"total-time", "total_time_minutes"},
	{"difficulty", "difficulty"},
	{"cuisine", "cuisine"},
	{"meal-type", "meal_type"},
	{"tag", "tags"},
	{"notes", "notes"},
	{"rating", "rating"},
}

func addRecipeScalarFlags(cmd *cobra.Command, description, sourceURL, sourceName *string, prepTime, cookTime, totalTime *int, difficulty, cuisine, mealType *string, tags *[]string, notes *string, rating *int) {
	cmd.Flags().StringVar(description, "description", "", "Short description")
	cmd.Flags().StringVar(sourceURL, "source-url", "", "Source URL")
	cmd.Flags().StringVar(sourceName, "source-name", "", "Source name")
	cmd.Flags().IntVar(prepTime, "prep-time", 0, "Prep time in minutes")
	cmd.Flags().IntVar(cookTime, "cook-time", 0, "Cook time in minutes")
	cmd.Flags().IntVar(totalTime, "total-time", 0, "Total time in minutes")
	cmd.Flags().StringVar(difficulty, "difficulty", "", "Difficulty (see: life recipes vocabulary)")
	cmd.Flags().StringVar(cuisine, "cuisine", "", "Cuisine (see: life recipes vocabulary)")
	cmd.Flags().StringVar(mealType, "meal-type", "", "Meal type (see: life recipes vocabulary)")
	cmd.Flags().StringArrayVar(tags, "tag", nil, "Tag (repeatable; replaces the tag list)")
	cmd.Flags().StringVar(notes, "notes", "", "Notes")
	cmd.Flags().IntVar(rating, "rating", 0, "Rating (1-5)")
}

// parseIngredientsJSON parses the --ingredients-json flag into ingredient inputs.
// An empty string yields an empty list (a recipe with no structured ingredients).
func parseIngredientsJSON(raw string) ([]api.RecipeIngredientInput, error) {
	if strings.TrimSpace(raw) == "" {
		return []api.RecipeIngredientInput{}, nil
	}
	var ingredients []api.RecipeIngredientInput
	if err := json.Unmarshal([]byte(raw), &ingredients); err != nil {
		return nil, goclikit.UsageError(fmt.Errorf("--ingredients-json is not a valid JSON array of ingredients: %w", err))
	}
	return ingredients, nil
}

// validJSONFlag ensures a required JSON-blob flag is present and well-formed,
// returning it as raw bytes for verbatim POSTing.
func validJSONFlag(name, raw string) (json.RawMessage, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, goclikit.UsageError(fmt.Errorf("%s is required", name))
	}
	if !json.Valid([]byte(raw)) {
		return nil, goclikit.UsageError(fmt.Errorf("%s is not valid JSON", name))
	}
	return json.RawMessage(raw), nil
}

func isEmptyRecipeUpdate(in api.RecipeUpdateInput) bool {
	return in.Name == nil && in.Instructions == nil && in.Description == nil && in.SourceURL == nil &&
		in.SourceName == nil && in.PrepTimeMinutes == nil && in.CookTimeMinutes == nil &&
		in.TotalTimeMinutes == nil && in.Servings == nil && in.Difficulty == nil && in.Cuisine == nil &&
		in.MealType == nil && in.Tags == nil && in.Notes == nil && in.Rating == nil && in.Ingredients == nil
}

func runRecipeList(cmd *cobra.Command, asJSON bool, fetch func(*api.Client) ([]api.Recipe, error)) error {
	client, err := newAPIClient(cmd.Context())
	if err != nil {
		return handleAPIError(err)
	}
	recipes, err := fetch(client)
	if err != nil {
		return handleAPIError(err)
	}
	if asJSON {
		return encodeJSON(cmd.OutOrStdout(), recipes)
	}
	printRecipesTable(cmd.OutOrStdout(), recipes)
	return nil
}

func printRecipesTable(out io.Writer, recipes []api.Recipe) {
	if len(recipes) == 0 {
		_, _ = fmt.Fprintln(out, "No recipes.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tRATING\tCUISINE\tMEAL\tTIME\tMADE\tNAME")
	for _, r := range recipes {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%d\t%s\n",
			r.ID, ratingStars(r.Rating), orNone(strValue(r.Cuisine)), orNone(strValue(r.MealType)),
			minutesLabel(r.TotalTimeMinutes), r.TimesMade, r.Name)
	}
	_ = tw.Flush()
}

func printIngredientSearchTable(out io.Writer, results []api.RecipeIngredientSearchResult, match string) {
	if len(results) == 0 {
		_, _ = fmt.Fprintln(out, "No matching recipes.")
		return
	}
	if match == "all" {
		_, _ = fmt.Fprintln(out, "--match all: each recipe contains every ingredient given.")
	} else {
		_, _ = fmt.Fprintln(out, "--match any: each recipe contains at least one ingredient given, most first.")
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tMATCHED\tNAME")
	for _, r := range results {
		_, _ = fmt.Fprintf(tw, "%d\t%d/%d\t%s\n", r.Recipe.ID, r.Coverage, r.TotalIngredients, r.Recipe.Name)
	}
	_ = tw.Flush()
}

func printRecipeDetail(out io.Writer, r api.Recipe) {
	_, _ = fmt.Fprintf(out, "%s\n", r.Name)
	_, _ = fmt.Fprintf(out, "  id:        %d\n", r.ID)
	_, _ = fmt.Fprintf(out, "  rating:    %s\n", ratingStars(r.Rating))
	_, _ = fmt.Fprintf(out, "  servings:  %d\n", r.Servings)
	_, _ = fmt.Fprintf(out, "  cuisine:   %s\n", orNone(strValue(r.Cuisine)))
	_, _ = fmt.Fprintf(out, "  meal:      %s\n", orNone(strValue(r.MealType)))
	_, _ = fmt.Fprintf(out, "  time:      %s\n", minutesLabel(r.TotalTimeMinutes))
	_, _ = fmt.Fprintf(out, "  made:      %d×\n", r.TimesMade)
	_, _ = fmt.Fprintf(out, "  tags:      %s\n", orNone(strings.Join(r.Tags, ", ")))
	if s := strValue(r.SourceName); s != "" {
		_, _ = fmt.Fprintf(out, "  source:    %s\n", s)
	}
	if s := strValue(r.Description); s != "" {
		_, _ = fmt.Fprintf(out, "  desc:      %s\n", s)
	}
	_, _ = fmt.Fprintln(out, "  ingredients:")
	for _, ing := range r.Ingredients {
		_, _ = fmt.Fprintf(out, "    - %s\n", ingredientLine(ing))
	}
	_, _ = fmt.Fprintf(out, "\n%s\n", r.Instructions)
	if s := strValue(r.Notes); s != "" {
		_, _ = fmt.Fprintf(out, "\nnotes: %s\n", s)
	}
}

// ingredientLine renders one ingredient, preferring scaled_quantity when present.
func ingredientLine(ing api.RecipeIngredient) string {
	var b strings.Builder
	qty := ing.Quantity
	if ing.ScaledQuantity != nil {
		qty = ing.ScaledQuantity
	}
	if qty != nil {
		b.WriteString(strconv.FormatFloat(*qty, 'g', -1, 64))
		b.WriteByte(' ')
	}
	if u := strValue(ing.Unit); u != "" {
		b.WriteString(u)
		b.WriteByte(' ')
	}
	b.WriteString(ing.Item)
	if n := strValue(ing.PrepNote); n != "" {
		b.WriteString(", ")
		b.WriteString(n)
	}
	if ing.IsOptional {
		b.WriteString(" (optional)")
	}
	return b.String()
}

// printCandidates renders AI-suggested candidates: names for humans, with a
// pointer to --json for the full objects needed by ai-save.
func printCandidates(out io.Writer, candidates []json.RawMessage) {
	if len(candidates) == 0 {
		_, _ = fmt.Fprintln(out, "No candidates.")
		return
	}
	_, _ = fmt.Fprintf(out, "%d candidate(s):\n", len(candidates))
	for i, raw := range candidates {
		var peek struct {
			Name    string `json:"name"`
			Cuisine string `json:"cuisine"`
		}
		_ = json.Unmarshal(raw, &peek)
		_, _ = fmt.Fprintf(out, "  %d. %s (%s)\n", i+1, peek.Name, orNone(peek.Cuisine))
	}
	_, _ = fmt.Fprintln(out, "Re-run with --json to get the full candidate objects for `ai-save`.")
}

// printImportCandidate summarizes a URL-import candidate; the full object (needed
// by ai-save-import) comes from --json.
func printImportCandidate(out io.Writer, raw json.RawMessage) {
	var peek struct {
		Kind      string                 `json:"kind"`
		Recipe    *struct{ Name string } `json:"recipe"`
		Technique *struct{ Name string } `json:"technique"`
	}
	_ = json.Unmarshal(raw, &peek)
	_, _ = fmt.Fprintf(out, "kind: %s\n", peek.Kind)
	if peek.Recipe != nil {
		_, _ = fmt.Fprintf(out, "  recipe:    %s\n", peek.Recipe.Name)
	}
	if peek.Technique != nil {
		_, _ = fmt.Fprintf(out, "  technique: %s\n", peek.Technique.Name)
	}
	_, _ = fmt.Fprintln(out, "Re-run with --json to get the full candidate for `ai-save-import`.")
}

// minutesLabel renders an optional minute count.
func minutesLabel(minutes *int) string {
	if minutes == nil {
		return "-"
	}
	return fmt.Sprintf("%dm", *minutes)
}
