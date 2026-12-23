package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/datapointchris/life/cli/internal/api"
	"github.com/datapointchris/life/cli/internal/prompt"
)

// The values --ownership and --progress take, as `books list`, `books create`
// and `books edit` each print them in help.
var (
	bookOwnershipValues = strings.Join(api.BookOwnerships, ", ")
	bookProgressValues  = strings.Join(api.BookProgresses, ", ")
)

// checkBookVocabulary refuses an --ownership or --progress that no book can
// hold, and respells an accepted one as the API stores it. `books list`,
// `books create` and `books edit` each call it before building a client, so a
// typo is a usage error on all three with the API unreachable.
func checkBookVocabulary(f *pflag.FlagSet, ownership, progress *string) error {
	for _, flag := range []struct {
		name    string
		value   *string
		choices []string
	}{
		{"ownership", ownership, api.BookOwnerships},
		{"progress", progress, api.BookProgresses},
	} {
		if !f.Changed(flag.name) {
			continue
		}
		canonical, err := prompt.OneOf(flag.choices)(*flag.value)
		if err != nil {
			return goclikit.UsageError(fmt.Errorf("--%s: %w", flag.name, err))
		}
		*flag.value = canonical
	}
	return nil
}

// checkBookDates refuses a date flag that is not a YYYY-MM-DD day. `books
// create` and `books edit` each call it before building a client, so a mistyped
// date is a usage error on both with the API unreachable.
func checkBookDates(f *pflag.FlagSet, v bookFlagVars) error {
	for _, flag := range []struct{ name, value string }{
		{"purchase-date", v.purchaseDate},
		{"sell-date", v.sellDate},
		{"read-start", v.readStart},
		{"read-finish", v.readFinish},
	} {
		if !f.Changed(flag.name) {
			continue
		}
		if err := validateDate(flag.value); err != nil {
			return goclikit.UsageError(fmt.Errorf("--%s: %w", flag.name, err))
		}
	}
	return nil
}

// bookFlagVars holds the flag targets shared by `books create` and `books edit`.
type bookFlagVars struct {
	title, author, isbn, goodreadsURL             string
	location, notes, ownership, progress          string
	review, rejectReason                          string
	tags                                          []string
	priority, rating                              int
	purchasePrice, sellPrice                      float64
	purchaseDate, sellDate, readStart, readFinish string
}

func newBooksCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "books",
		Short: "List, inspect, search, and manage your books",
		Long: "Your book catalog: what you own, where each book is in the reading cycle,\n" +
			"and what is queued next. `list --progress reading` is the reading-now view.",
		Example: "  life books list --progress reading  what you are reading right now\n" +
			"  life books list --limit 10          the ten to read next\n" +
			"  life books search dune              find a book by title, author or tag",
	})
	goclikit.WithRecoveryHints(cmd, "Search books by title, author, or tags: life books search <query>")
	splitReadingFromChanging(cmd)
	cmd.AddCommand(inGroup(groupReading,
		newBooksListCommand(),
		newBooksShowCommand(),
		newBooksISBNCommand(),
		newBooksSearchCommand(),
	)...)
	cmd.AddCommand(inGroup(groupChanging, newBooksCreateCommand(), newBooksEditCommand(), newBooksDeleteCommand())...)
	return cmd
}

func newBooksListCommand() *cobra.Command {
	var (
		filter api.BookFilter
		asJSON bool
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List books by priority",
		Long: "List the catalog in reading-priority order. The two filters narrow\n" +
			"together: --progress asks where a book is in the reading cycle,\n" +
			"--ownership asks whether it is on the shelf.\n" +
			"\n" +
			"--since/--until bound the day a book was finished, and either works\n" +
			"without the other. Anything unread, in progress, or abandoned has no\n" +
			"finish date, so it falls outside every window.\n" +
			"\n" +
			"--limit caps what the filters left, so it takes the highest-priority books\n" +
			"of the narrowed set rather than filtering a capped slice.",
		Example: "  life books list                      the whole catalog, highest priority first\n" +
			"  life books list --progress reading   what you are reading right now\n" +
			"  life books list --progress unread --ownership owned\n" +
			"                                      owned but not started — what to pick up next\n" +
			"  life books list --limit 10           the ten to read next\n" +
			"  life books list --since 2026-01-01   what you have finished this year",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkBookVocabulary(cmd.Flags(), &filter.Ownership, &filter.Progress); err != nil {
				return err
			}
			window, err := readWindow(cmd)
			if err != nil {
				return err
			}
			return runBookList(cmd, asJSON, func(c *api.Client) ([]api.Book, error) {
				return c.ListBooks(cmd.Context(), filter, window, api.DayZone(LocalZoneName()), limitFlag(cmd))
			})
		},
	}
	cmd.Flags().StringVar(&filter.Ownership, "ownership", "", "Filter by ownership: "+bookOwnershipValues)
	cmd.Flags().StringVar(&filter.Progress, "progress", "", "Filter by reading progress: "+bookProgressValues)
	addWindowFlags(cmd, "books finished")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output books as JSON to stdout")
	addLimitFlag(cmd, &limit)
	return cmd
}

func newBooksSearchCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "search <query>",
		Short:   "Search books by title, author, or tags",
		Long:    "Comma-separated terms preserve phrases (\"shadow work,Jung\"); otherwise\nwhitespace splits into keywords matched against any field.",
		Example: "  life books search Kleppmann\n  life books search \"shadow work,Jung\"",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runBookList(cmd, asJSON, func(c *api.Client) ([]api.Book, error) {
				return c.SearchBooks(cmd.Context(), args[0])
			})
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output books as JSON to stdout")
	return cmd
}

func newBooksShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <book-id>",
		Short:   "Show a single book",
		Example: "  life books show 140",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("book id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			book, err := client.GetBook(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), book)
			}
			printBookDetail(cmd.OutOrStdout(), book)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the book as JSON to stdout")
	return cmd
}

func newBooksISBNCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "isbn <isbn>",
		Short:   "Look up a book by ISBN",
		Example: "  life books isbn 9781449373320",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			book, err := client.GetBookByISBN(cmd.Context(), args[0])
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), book)
			}
			printBookDetail(cmd.OutOrStdout(), book)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the book as JSON to stdout")
	return cmd
}

func newBooksCreateCommand() *cobra.Command {
	var (
		v      bookFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "create --title <title> --author <author> --tag <tag> [flags]",
		Short:   "Create a new book",
		Example: "  life books create --title \"DDIA\" --author Kleppmann --tag databases --tag systems",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f := cmd.Flags()
			if err := requireFlags(cmd, "title", "author", "tag"); err != nil {
				return err
			}
			if err := checkBookVocabulary(f, &v.ownership, &v.progress); err != nil {
				return err
			}
			if err := checkBookDates(f, v); err != nil {
				return err
			}
			in := api.BookCreateInput{Title: v.title, Author: v.author, Tags: v.tags}
			in.ISBN = strFlag(f, "isbn", &v.isbn)
			in.GoodreadsURL = strFlag(f, "goodreads-url", &v.goodreadsURL)
			in.Priority = intFlag(f, "priority", &v.priority)
			in.Rating = intFlag(f, "rating", &v.rating)
			in.Location = strFlag(f, "location", &v.location)
			in.Notes = strFlag(f, "notes", &v.notes)
			in.Ownership = strFlag(f, "ownership", &v.ownership)
			in.Progress = strFlag(f, "progress", &v.progress)
			in.Review = strFlag(f, "review", &v.review)
			in.RejectReason = strFlag(f, "reject-reason", &v.rejectReason)
			in.PurchaseDate = strFlag(f, "purchase-date", &v.purchaseDate)
			in.PurchasePrice = floatFlag(f, "purchase-price", &v.purchasePrice)
			in.SellDate = strFlag(f, "sell-date", &v.sellDate)
			in.SellPrice = floatFlag(f, "sell-price", &v.sellPrice)
			in.ReadStartDate = strFlag(f, "read-start", &v.readStart)
			in.ReadFinishDate = strFlag(f, "read-finish", &v.readFinish)

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			book, err := client.CreateBook(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), book)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created book %q by %s (id %d)\n", book.Title, book.Author, book.ID)
			return nil
		},
	}
	addBookFlags(cmd, &v)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created book as JSON to stdout")
	return cmd
}

func newBooksEditCommand() *cobra.Command {
	var (
		v      bookFlagVars
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "edit <book-id> [flags]",
		Short: "Change fields on an existing book",
		Long: "Update only the fields whose flags you pass. --progress and --read-finish are\n" +
			"separate fields, so marking a book finished takes both.",
		Example: "  life books edit 140 --progress reading --read-start 2026-07-01\n" +
			"  life books edit 140 --progress read --read-finish 2026-07-20",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("book id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			if err := checkBookVocabulary(f, &v.ownership, &v.progress); err != nil {
				return err
			}
			if err := checkBookDates(f, v); err != nil {
				return err
			}
			in := api.BookUpdateInput{}
			in.Title = strFlag(f, "title", &v.title)
			in.Author = strFlag(f, "author", &v.author)
			if f.Changed("tag") {
				in.Tags = v.tags
			}
			in.ISBN = strFlag(f, "isbn", &v.isbn)
			in.GoodreadsURL = strFlag(f, "goodreads-url", &v.goodreadsURL)
			in.Priority = intFlag(f, "priority", &v.priority)
			in.Rating = intFlag(f, "rating", &v.rating)
			in.Location = strFlag(f, "location", &v.location)
			in.Notes = strFlag(f, "notes", &v.notes)
			in.Ownership = strFlag(f, "ownership", &v.ownership)
			in.Progress = strFlag(f, "progress", &v.progress)
			in.Review = strFlag(f, "review", &v.review)
			in.RejectReason = strFlag(f, "reject-reason", &v.rejectReason)
			in.PurchaseDate = strFlag(f, "purchase-date", &v.purchaseDate)
			in.PurchasePrice = floatFlag(f, "purchase-price", &v.purchasePrice)
			in.SellDate = strFlag(f, "sell-date", &v.sellDate)
			in.SellPrice = floatFlag(f, "sell-price", &v.sellPrice)
			in.ReadStartDate = strFlag(f, "read-start", &v.readStart)
			in.ReadFinishDate = strFlag(f, "read-finish", &v.readFinish)

			if isEmptyBookUpdate(in) {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag"))
			}

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			book, err := client.UpdateBook(cmd.Context(), id, in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), book)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated book %q (id %d)\n", book.Title, book.ID)
			return nil
		},
	}
	addBookFlags(cmd, &v)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated book as JSON to stdout")
	return cmd
}

func newBooksDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <book-id>",
		Short:   "Delete a book",
		Example: "  life books delete 140 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("book id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			book, err := client.GetBook(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				ok, err := confirm(cmd,
					fmt.Sprintf("Delete book %q by %s (id %d)?", book.Title, book.Author, book.ID))
				if err != nil {
					return err
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteBook(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted book %q (id %d)\n", book.Title, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

// addBookFlags registers the shared create/edit flags on cmd.
func addBookFlags(cmd *cobra.Command, v *bookFlagVars) {
	f := cmd.Flags()
	f.StringVar(&v.title, "title", "", "Book title (required on create)")
	f.StringVar(&v.author, "author", "", "Author (required on create)")
	f.StringArrayVar(&v.tags, "tag", nil, "Tag (repeatable; at least one required on create)")
	f.StringVar(&v.isbn, "isbn", "", "ISBN")
	f.StringVar(&v.goodreadsURL, "goodreads-url", "", "Goodreads URL")
	f.IntVar(&v.priority, "priority", 0, "Reading priority; the lowest number is read first")
	f.IntVar(&v.rating, "rating", 0, "Rating, from 1 to 10")
	f.StringVar(&v.location, "location", "", "Physical/shelf location")
	f.StringVar(&v.notes, "notes", "", "Notes")
	f.StringVar(&v.ownership, "ownership", "", "Ownership: "+bookOwnershipValues)
	f.StringVar(&v.progress, "progress", "", "Reading progress: "+bookProgressValues)
	f.StringVar(&v.review, "review", "", "Review text")
	f.StringVar(&v.rejectReason, "reject-reason", "", "Reason for rejecting the book")
	f.StringVar(&v.purchaseDate, "purchase-date", "", "Day bought, YYYY-MM-DD")
	f.Float64Var(&v.purchasePrice, "purchase-price", 0, "Purchase price")
	f.StringVar(&v.sellDate, "sell-date", "", "Day sold, YYYY-MM-DD")
	f.Float64Var(&v.sellPrice, "sell-price", 0, "Sell price")
	f.StringVar(&v.readStart, "read-start", "", "Day reading started, YYYY-MM-DD")
	f.StringVar(&v.readFinish, "read-finish", "", "Day reading finished, YYYY-MM-DD")
}

// isEmptyBookUpdate reports whether no fields were set on a partial update.
func isEmptyBookUpdate(in api.BookUpdateInput) bool {
	return in.Title == nil && in.Author == nil && in.Tags == nil && in.ISBN == nil &&
		in.GoodreadsURL == nil && in.Priority == nil && in.Rating == nil && in.Location == nil &&
		in.Notes == nil && in.Ownership == nil && in.Progress == nil && in.Review == nil &&
		in.RejectReason == nil && in.PurchaseDate == nil && in.PurchasePrice == nil &&
		in.SellDate == nil && in.SellPrice == nil && in.ReadStartDate == nil && in.ReadFinishDate == nil
}

// strFlag / intFlag / floatFlag return a pointer to the flag's value if the user
// set it, else nil — the omitempty partial-update idiom, factored for the many
// optional book fields.
func strFlag(f *pflag.FlagSet, name string, v *string) *string {
	if f.Changed(name) {
		return v
	}
	return nil
}

func intFlag(f *pflag.FlagSet, name string, v *int) *int {
	if f.Changed(name) {
		return v
	}
	return nil
}

func floatFlag(f *pflag.FlagSet, name string, v *float64) *float64 {
	if f.Changed(name) {
		return v
	}
	return nil
}

func runBookList(cmd *cobra.Command, asJSON bool, fetch func(*api.Client) ([]api.Book, error)) error {
	client, err := newAPIClient(cmd.Context())
	if err != nil {
		return handleAPIError(err)
	}
	books, err := fetch(client)
	if err != nil {
		return handleAPIError(err)
	}
	if asJSON {
		return encodeJSON(cmd.OutOrStdout(), books)
	}
	printBooksTable(cmd.OutOrStdout(), books)
	return nil
}

func printBooksTable(out io.Writer, books []api.Book) {
	if len(books) == 0 {
		_, _ = fmt.Fprintln(out, "No books.")
		return
	}
	header := []string{"ID", "PROGRESS", "OWNED", "RATING"}
	rows := make([][]string, len(books))
	authorWidth := len("AUTHOR")
	for i, b := range books {
		rows[i] = []string{strconv.Itoa(b.ID), b.Progress, b.Ownership, intOrDash(b.Rating)}
		authorWidth = max(authorWidth, utf8.RuneCountInString(strings.Join(strings.Fields(b.Author), " ")))
	}
	authorWidth = min(authorWidth, bookAuthorWidth)
	titleWidth := max(listWidth()-leadingWidth(header, rows)-columnGap-authorWidth, minFreeTextWidth)

	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t")+"\tTITLE\tAUTHOR")
	for i, b := range books {
		writeRow(tw, append(oneLine(rows[i]...), wrapCell(b.Title, titleWidth), wrapCell(b.Author, authorWidth))...)
	}
	_ = tw.Flush()
}

// bookAuthorWidth is the most of a book row AUTHOR takes before it wraps, which
// fits most names whole and leaves TITLE the larger share.
const bookAuthorWidth = 20

func printBookDetail(out io.Writer, b api.Book) {
	_, _ = fmt.Fprintf(out, "%s\n", b.Title)
	_, _ = fmt.Fprintf(out, "  id:       %d\n", b.ID)
	_, _ = fmt.Fprintf(out, "  author:   %s\n", b.Author)
	_, _ = fmt.Fprintf(out, "  tags:     %s\n", orNone(strings.Join(b.Tags, ", ")))
	_, _ = fmt.Fprintf(out, "  ownership: %s\n", b.Ownership)
	_, _ = fmt.Fprintf(out, "  progress: %s\n", b.Progress)
	if b.Rating != nil {
		_, _ = fmt.Fprintf(out, "  rating:   %d\n", *b.Rating)
	}
	if b.Priority != nil {
		_, _ = fmt.Fprintf(out, "  priority: %d\n", *b.Priority)
	}
	if s := strValue(b.ISBN); s != "" {
		_, _ = fmt.Fprintf(out, "  isbn:     %s\n", s)
	}
	if s := strValue(b.Location); s != "" {
		_, _ = fmt.Fprintf(out, "  location: %s\n", s)
	}
	if b.ReadStartDate != nil {
		_, _ = fmt.Fprintf(out, "  reading:  started %s\n", *b.ReadStartDate)
	}
	if b.ReadFinishDate != nil {
		_, _ = fmt.Fprintf(out, "  finished: %s\n", *b.ReadFinishDate)
	}
	if s := strValue(b.Notes); s != "" {
		_, _ = fmt.Fprintf(out, "  notes:    %s\n", s)
	}
	if s := strValue(b.Review); s != "" {
		_, _ = fmt.Fprintf(out, "  review:   %s\n", s)
	}
}

// intOrDash renders a nullable int as an em dash when absent.
func intOrDash(n *int) string {
	if n == nil {
		return "—"
	}
	return fmt.Sprintf("%d", *n)
}
