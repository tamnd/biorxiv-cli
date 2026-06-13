package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) searchCmd() *cobra.Command {
	var days int
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search recent preprints by keyword",
		Long: `Search bioRxiv preprints by keyword. Fetches recent preprints over a date
window and filters by title and abstract. All words in <query> must appear
(case-insensitive AND match). Default window: last 90 days.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			n := a.effectiveLimit(20)
			a.progressf("searching %q over last %d days (limit %d)...", query, days, n)
			results, err := a.client.Search(cmd.Context(), query, days, n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(results, len(results))
		},
	}
	cmd.Flags().IntVar(&days, "days", 90, "date window to search (days back from today)")
	return cmd
}
