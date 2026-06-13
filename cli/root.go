// Package cli builds the biorxiv command tree on top of the biorxiv library.
package cli

import (
	"github.com/spf13/cobra"
)

// Build metadata, set via -ldflags at release time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// Root builds the root command and its subtree.
func Root() *cobra.Command {
	root := &cobra.Command{
		Use:   "biorxiv",
		Short: "Browse bioRxiv preprints for life sciences",
		Long: `Browse bioRxiv preprints for life sciences

This is a fresh scaffold. Add your commands here on top of the biorxiv
library package, then wire them into Root with root.AddCommand.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(newVersionCmd())
	// TODO: root.AddCommand(newGetCmd()), etc.
	return root
}
