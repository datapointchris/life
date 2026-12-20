package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/life/cli/internal/api"
)

func newArticlesCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "articles",
		Short: "List, inspect, search, and manage your saved articles",
		Long: "Your saved-article reading list: what is unread, what is archived, and the\n" +
			"favorites due for a re-read.",
		Example: "  life articles list --unread  what is still waiting to be read\n" +
			"  life articles show 42        one article in full\n" +
			"  life articles current        the article being read now",
	})
	goclikit.WithRecoveryHints(cmd,
		"List every article: life articles list",
		"Search articles by title, tag, summary or notes: life articles search <terms>",
	)
	splitReadingFromChanging(cmd)
	cmd.AddGroup(&cobra.Group{ID: groupArticleImports, Title: "Import commands:"})
	cmd.AddCommand(inGroup(groupReading,
		newArticlesListCommand(),
		newArticlesShowCommand(),
		newArticlesCurrentCommand(),
		newArticlesSearchCommand(),
	)...)
	cmd.AddCommand(inGroup(groupChanging,
		newArticlesCreateCommand(),
		newArticlesEditCommand(),
		newArticlesReadCommand(),
		newArticlesDeleteCommand(),
		newArticlesImportCommand(),
	)...)
	cmd.AddCommand(inGroup(groupArticleImports, newArticleImportsCommand())...)
	return cmd
}

func newArticleImportsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "imports",
		Short: "Follow a bulk-import batch by the id `import` printed",
		Long: "`life articles import` queues its URLs as one batch and returns at once.\n" +
			"The articles are fetched and saved in the background, and the batch\n" +
			"id it printed is how you follow them here.",
		Example: "  # how far that batch got, and which URLs failed\n" +
			"  life articles imports status 3297f0e3-85d6-43d7-8a19-cdb0e3cc84a7",
	})
	// The API deletes a completed batch once BATCH_TTL in
	// life/api/bulk_article_import.py has passed, so a 404 here is usually age
	// rather than a wrong id. No command lists batches, so the hint points at
	// what the import saved.
	goclikit.WithRecoveryHints(cmd,
		"A batch is kept for 24 hours — see what the import saved: life articles list",
	)
	cmd.AddCommand(newArticleImportsStatusCommand())
	return cmd
}

func newArticlesImportCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "import <url> [url...]",
		Short: "Bulk-import articles from URLs (async)",
		Long: "Enqueue one or more URLs to be fetched and saved in the background, each under\n" +
			"its page's title. Returns a batch id — poll it with\n" +
			"`life articles imports status <batch-id>`.",
		Example: "  life articles import https://a.com/post https://b.com/post\n" +
			"  life articles import https://a.com/post --json",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			batch, err := client.BulkImportArticles(cmd.Context(), args)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), batch)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Queued %d URL(s) as batch %s (status: %s)\n", batch.Total, batch.BatchID, batch.Status)
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Poll with: life articles imports status %s\n", batch.BatchID)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the batch handle as JSON to stdout")
	return cmd
}

func newArticleImportsStatusCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status <batch-id>",
		Short: "Check the progress of a bulk import batch",
		Long: "Prints how many of the batch's URLs are processed, each article saved, and\n" +
			"each URL that failed with its error.",
		Example: "  # is that batch done yet\n" +
			"  life articles imports status 3297f0e3-85d6-43d7-8a19-cdb0e3cc84a7\n\n" +
			"  # the same, for a script polling it\n" +
			"  life articles imports status 3297f0e3-85d6-43d7-8a19-cdb0e3cc84a7 --json",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			status, err := client.BulkImportStatus(cmd.Context(), args[0])
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), status)
			}
			printBulkImportStatus(cmd.OutOrStdout(), status)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the batch status as JSON to stdout")
	return cmd
}

func printBulkImportStatus(out io.Writer, s api.ArticleBulkImportStatus) {
	_, _ = fmt.Fprintf(out, "batch %s\n", s.BatchID)
	_, _ = fmt.Fprintf(out, "  status:    %s\n", s.Status)
	_, _ = fmt.Fprintf(out, "  progress:  %d/%d processed\n", s.Processed, s.Total)
	_, _ = fmt.Fprintf(out, "  succeeded: %d\n", s.Succeeded)
	_, _ = fmt.Fprintf(out, "  failed:    %d\n", s.FailedCount)
	for _, r := range s.Results {
		_, _ = fmt.Fprintf(out, "  + %s (%s)\n", r.Title, r.URL)
	}
	for _, e := range s.Errors {
		_, _ = fmt.Fprintf(out, "  x %s — %s\n", e.URL, firstLine(e.Error))
	}
}

// firstLine trims a multi-line error to its first line for table/summary display.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func newArticlesListCommand() *cobra.Command {
	var (
		favorites bool
		archived  bool
		unread    bool
		asJSON    bool
		limit     int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List articles",
		Long: "List articles ordered by title. The filters are tri-state: pass --favorites\n" +
			"for favorites due for re-read, --favorites=false to exclude favorites, or\n" +
			"omit it to ignore the filter. Same for --archived and --unread.\n" +
			"\n" +
			"A favorite is due once it was last read longer ago than its --review-days.\n" +
			"One never read is due, and one with no --review-days drops off once read.\n" +
			"\n" +
			"--since/--until bound when an article was last read, and either works\n" +
			"without the other. A never-read article has no such date, so it falls\n" +
			"outside every window.\n" +
			"\n" +
			"--limit caps what the filters left, so it takes the first titles of the\n" +
			"narrowed set rather than filtering a capped slice.",
		Example: "  life articles list\n" +
			"  life articles list --unread\n" +
			"  life articles list --unread --limit 5\n" +
			"  life articles list --archived=false\n" +
			"  life articles list --since 2026-08-01 --until 2026-08-31",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			window, err := readWindow(cmd)
			if err != nil {
				return err
			}
			return runArticleList(cmd, asJSON, func(c *api.Client) ([]api.Article, error) {
				return c.ListArticles(cmd.Context(),
					boolFlagPtr(cmd, "favorites"), boolFlagPtr(cmd, "archived"), boolFlagPtr(cmd, "unread"),
					window, limitFlag(cmd))
			})
		},
	}
	cmd.Flags().BoolVar(&favorites, "favorites", false, "Filter by favorite status (favorites due for re-read)")
	cmd.Flags().BoolVar(&archived, "archived", false, "Filter by archived status")
	cmd.Flags().BoolVar(&unread, "unread", false, "Filter by never-read status")
	addWindowFlags(cmd, "articles last read")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output articles as JSON to stdout")
	addLimitFlag(cmd, &limit)
	return cmd
}

func newArticlesSearchCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "search <terms>",
		Short: "Search articles by title, tag, summary or notes",
		Long: "Each comma-separated term matches part of an article's title, tags, summary\n" +
			"or notes, ignoring case (\"python,databases\" finds articles that mention either).",
		Example: "  life articles search databases\n  life articles search \"python,systems\"",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runArticleList(cmd, asJSON, func(c *api.Client) ([]api.Article, error) {
				return c.SearchArticles(cmd.Context(), args[0])
			})
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output articles as JSON to stdout")
	return cmd
}

func newArticlesShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "show <article-id>",
		Short:   "Show a single article",
		Example: "  life articles show 42",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("article id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			article, err := client.GetArticle(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), article)
			}
			printArticleDetail(cmd.OutOrStdout(), article)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the article as JSON to stdout")
	return cmd
}

func newArticlesCurrentCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "current",
		Short:   "Show the current article (the one being read)",
		Example: "  life articles current",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			article, err := client.GetCurrentArticle(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), article)
			}
			if article == nil {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No current article.")
				return nil
			}
			printArticleDetail(cmd.OutOrStdout(), *article)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the article (or null) as JSON to stdout")
	return cmd
}

func newArticlesCreateCommand() *cobra.Command {
	var (
		articleURL string
		notes      string
		asJSON     bool
	)
	cmd := &cobra.Command{
		Use:   "create --url <url> [--notes <notes>]",
		Short: "Save an article from a URL",
		Long:  "Fetch the URL and save it as a new article under its page's title, with no\nsummary and no tags.",
		Example: "  life articles create --url https://example.com/post\n" +
			"  life articles create --url https://example.com/post --notes \"for the DB deep-dive\"",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if articleURL == "" {
				return goclikit.UsageError(fmt.Errorf("--url is required"))
			}
			in := api.ArticleCreateFromURLInput{URL: articleURL}
			in.Notes = strFlag(cmd.Flags(), "notes", &notes)

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			article, err := client.CreateArticleFromURL(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), article)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Saved article %q (id %d)\n", article.Title, article.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&articleURL, "url", "", "URL of the article to save")
	cmd.Flags().StringVar(&notes, "notes", "", "Notes to attach to the article")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created article as JSON to stdout")
	return cmd
}

func newArticlesEditCommand() *cobra.Command {
	var (
		title      string
		tags       []string
		summary    string
		notes      string
		favorite   bool
		current    bool
		archived   bool
		saved      string
		lastRead   string
		readCount  int
		reviewDays int
		asJSON     bool
	)
	cmd := &cobra.Command{
		Use:     "edit <article-id> [flags]",
		Short:   "Change fields on an existing article",
		Long:    "Update only the fields whose flags you pass.",
		Example: "  life articles edit 42 --favorite --review-days 30\n  life articles edit 42 --tag python --tag databases\n  life articles edit 42 --saved 2019-03-04T17:20:00Z",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("article id", args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			in := api.ArticleUpdateInput{}
			in.Title = strFlag(f, "title", &title)
			if f.Changed("tag") {
				in.Tags = tags
			}
			in.Summary = strFlag(f, "summary", &summary)
			in.Notes = strFlag(f, "notes", &notes)
			in.IsFavorite = boolFlagPtr(cmd, "favorite")
			in.IsCurrent = boolFlagPtr(cmd, "current")
			in.IsArchived = boolFlagPtr(cmd, "archived")
			if f.Changed("saved") {
				instant, err := flagInstant("saved", saved, time.Local)
				if err != nil {
					return err
				}
				in.SaveDate = &instant
			}
			if f.Changed("last-read") {
				instant, err := flagInstant("last-read", lastRead, time.Local)
				if err != nil {
					return err
				}
				in.LastReadDate = &instant
			}
			in.ReadCount = intFlag(f, "read-count", &readCount)
			in.ReviewDays = intFlag(f, "review-days", &reviewDays)

			if isEmptyArticleUpdate(in) {
				return goclikit.UsageError(fmt.Errorf("nothing to change — pass at least one field flag"))
			}

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			article, err := client.UpdateArticle(cmd.Context(), id, in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), article)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated article %q (id %d)\n", article.Title, article.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "Article title")
	cmd.Flags().StringArrayVar(&tags, "tag", nil, "Tag (repeatable; replaces the tag list)")
	cmd.Flags().StringVar(&summary, "summary", "", "Summary text")
	cmd.Flags().StringVar(&notes, "notes", "", "Notes")
	cmd.Flags().BoolVar(&favorite, "favorite", false, "Mark as favorite (--favorite or --favorite=false)")
	cmd.Flags().BoolVar(&current, "current", false, "Mark as the current article (--current or --current=false)")
	cmd.Flags().BoolVar(&archived, "archived", false, "Mark as archived (--archived or --archived=false)")
	cmd.Flags().StringVar(&saved, "saved", "",
		"Day or time the article was saved, on this machine's clock (e.g. 2019-03-04 or 2019-03-04T17:20:00; an RFC3339 offset is kept)")
	cmd.Flags().StringVar(&lastRead, "last-read", "",
		"Last-read day or time on this machine's clock (e.g. 2026-07-24 or 2026-07-24T09:00:00; an RFC3339 offset is kept)")
	cmd.Flags().IntVar(&readCount, "read-count", 0, "Read count")
	cmd.Flags().IntVar(&reviewDays, "review-days", 0, "Days between re-reads for a favorite")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated article as JSON to stdout")
	return cmd
}

var errInstantFormat = errors.New("is not a day or a time")

// flagInstant turns the value of the date flag named flag into the RFC3339
// instant the API requires. A bare day or a time with no offset is read on
// loc's clock. A bare day is noon there, so its day stays the same in any zone
// within twelve hours.
func flagInstant(flag, value string, loc *time.Location) (string, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.Format(time.RFC3339), nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", value, loc); err == nil {
		return t.Format(time.RFC3339), nil
	}
	if day, err := time.ParseInLocation(dayLayout, value, loc); err == nil {
		return time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, loc).Format(time.RFC3339), nil
	}
	return "", goclikit.UsageError(fmt.Errorf("--%s %w: %q — expected 2026-07-24, 2026-07-24T09:00:00 or RFC3339", flag, errInstantFormat, value))
}

func newArticlesReadCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "read <article-id>",
		Short:   "Mark an article read (archive it, bump read count, stamp now)",
		Long:    "Fetch the article for its current read count, then archive it, increment the\nread count, and set the last-read date to now.",
		Example: "  life articles read 42",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("article id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			article, err := client.GetArticle(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			archived := true
			nextCount := article.ReadCount + 1
			now := time.Now().Format(time.RFC3339)
			updated, err := client.UpdateArticle(cmd.Context(), id, api.ArticleUpdateInput{
				IsArchived:   &archived,
				ReadCount:    &nextCount,
				LastReadDate: &now,
			})
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), updated)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Marked article %q read (id %d, read %d×)\n",
				updated.Title, updated.ID, updated.ReadCount)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated article as JSON to stdout")
	return cmd
}

func newArticlesDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <article-id>",
		Short:   "Delete an article",
		Example: "  life articles delete 42 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseIntArg("article id", args[0])
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			article, err := client.GetArticle(cmd.Context(), id)
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				ok, err := confirm(cmd,
					fmt.Sprintf("Delete article %q (id %d)?", article.Title, article.ID))
				if err != nil {
					return err
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteArticle(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted article %q (id %d)\n", article.Title, id)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

// isEmptyArticleUpdate reports whether no fields were set on a partial update.
func isEmptyArticleUpdate(in api.ArticleUpdateInput) bool {
	return in.Title == nil && in.Tags == nil && in.Summary == nil && in.Notes == nil &&
		in.IsFavorite == nil && in.IsCurrent == nil && in.IsArchived == nil &&
		in.SaveDate == nil && in.LastReadDate == nil && in.ReadCount == nil && in.ReviewDays == nil
}

func runArticleList(cmd *cobra.Command, asJSON bool, fetch func(*api.Client) ([]api.Article, error)) error {
	client, err := newAPIClient(cmd.Context())
	if err != nil {
		return handleAPIError(err)
	}
	articles, err := fetch(client)
	if err != nil {
		return handleAPIError(err)
	}
	if asJSON {
		return encodeJSON(cmd.OutOrStdout(), articles)
	}
	printArticlesTable(cmd.OutOrStdout(), articles)
	return nil
}

func printArticlesTable(out io.Writer, articles []api.Article) {
	if len(articles) == 0 {
		_, _ = fmt.Fprintln(out, "No articles.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tFAV\tARCH\tREADS\tTITLE\tTAGS")
	for _, a := range articles {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%s\t%s\n",
			a.ID, yesNo(a.IsFavorite), yesNo(a.IsArchived), a.ReadCount, a.Title, strings.Join(a.Tags, ", "))
	}
	_ = tw.Flush()
}

func printArticleDetail(out io.Writer, a api.Article) {
	_, _ = fmt.Fprintf(out, "%s\n", a.Title)
	_, _ = fmt.Fprintf(out, "  id:        %d\n", a.ID)
	_, _ = fmt.Fprintf(out, "  url:       %s\n", a.URL)
	_, _ = fmt.Fprintf(out, "  tags:      %s\n", orNone(strings.Join(a.Tags, ", ")))
	_, _ = fmt.Fprintf(out, "  favorite:  %s\n", yesNo(a.IsFavorite))
	_, _ = fmt.Fprintf(out, "  current:   %s\n", yesNo(a.IsCurrent))
	_, _ = fmt.Fprintf(out, "  archived:  %s\n", yesNo(a.IsArchived))
	_, _ = fmt.Fprintf(out, "  reads:     %d\n", a.ReadCount)
	_, _ = fmt.Fprintf(out, "  saved:     %s\n", localDay(a.SaveDate))
	if a.LastReadDate != nil {
		_, _ = fmt.Fprintf(out, "  last read: %s\n", localDay(*a.LastReadDate))
	}
	if a.ReviewDays != nil {
		_, _ = fmt.Fprintf(out, "  review:    every %d days\n", *a.ReviewDays)
	}
	if s := strValue(a.Summary); s != "" {
		_, _ = fmt.Fprintf(out, "  summary:   %s\n", s)
	}
	if s := strValue(a.Notes); s != "" {
		_, _ = fmt.Fprintf(out, "  notes:     %s\n", s)
	}
	if s := strValue(a.SourceKey); s != "" {
		_, _ = fmt.Fprintf(out, "  source:    %s\n", s)
	}
}
