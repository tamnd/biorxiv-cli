package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) paperCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "paper <doi>",
		Short: "Fetch a single preprint by DOI",
		Long:  "Fetch metadata for one bioRxiv preprint. The DOI may be given with or without the https://doi.org/ prefix.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			doi := args[0]
			a.progressf("fetching preprint %s...", doi)
			p, err := a.client.Paper(cmd.Context(), doi)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.render([]any{p})
		},
	}
}
