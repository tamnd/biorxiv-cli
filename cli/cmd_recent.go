package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) recentCmd() *cobra.Command {
	var days int
	cmd := &cobra.Command{
		Use:   "recent",
		Short: "List recent bioRxiv preprints",
		Long:  "Fetch the most recent preprints from bioRxiv. Default: last 30 days, up to 20 results.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			n := a.effectiveLimit(20)
			a.progressf("fetching %d recent preprints (last %d days)...", n, days)
			preprints, err := a.client.Recent(cmd.Context(), days, n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(preprints, len(preprints))
		},
	}
	cmd.Flags().IntVar(&days, "days", 30, "number of days to look back")
	return cmd
}
