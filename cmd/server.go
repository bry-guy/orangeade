package cmd

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/bry-guy/orangeade/server"
)

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Run the orangeade server.",
	Long:  `Listen on a Unix socket and handle remote clipboard and http(s) open requests.`,
	Run: func(cmd *cobra.Command, args []string) {
		runServer()
	},
}

func init() {
	rootCmd.AddCommand(serverCmd)
}

func runServer() {
	if err := server.Serve(socketFile); err != nil {
		slog.Error(fmt.Sprintf("server failed: %s", err.Error()))
		os.Exit(1)
	}
}
