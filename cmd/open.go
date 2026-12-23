package cmd

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/bry-guy/orangeade/client"
)

var openCmd = &cobra.Command{
	Use:   "open <url>",
	Short: "Open an http(s) URL in the server machine's browser.",
	Long:  `Send an http:// or https:// URL to the orangeade server to open in the local browser.`,
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		runOpen(args[0])
	},
}

func init() {
	rootCmd.AddCommand(openCmd)
}

func runOpen(rawURL string) {
	c := client.New(socketFile)
	if err := c.Open(rawURL); err != nil {
		slog.Error(fmt.Sprintf("unable to open URL: %s", err.Error()))
		os.Exit(1)
	}
}
