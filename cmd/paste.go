package cmd

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/bry-guy/orangeade/client"
)

var pasteCmd = &cobra.Command{
	Use:   "paste",
	Short: "Paste content from server clipboard.",
	Long:  `Read clipboard contents from the remote orangeade server and print to stdout.`,
	Run: func(cmd *cobra.Command, args []string) {
		runPaste()
	},
}

func init() {
	rootCmd.AddCommand(pasteCmd)
}

func runPaste() {
	c := client.New(socketFile)
	text, err := c.Paste()
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}

	_, _ = fmt.Print(text)
}
