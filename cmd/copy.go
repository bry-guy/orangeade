package cmd

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bry-guy/orangeade/client"
)

var copyCmd = &cobra.Command{
	Use:   "copy [text...]",
	Short: "Copy text from stdin or argument to server clipboard.",
	Long:  `Copy text from stdin or arguments to the remote orangeade server clipboard.`,
	Run: func(cmd *cobra.Command, args []string) {
		runCopy(strings.Join(args, " "))
	},
}

func init() {
	rootCmd.AddCommand(copyCmd)
}

func runCopy(argText string) {
	text := argText

	stdinStat, err := os.Stdin.Stat()
	if err != nil {
		slog.Error(fmt.Sprintf("unable to stat stdin: %s", err.Error()))
		os.Exit(1)
	}

	if (stdinStat.Mode() & os.ModeCharDevice) == 0 {
		stdin, err := io.ReadAll(os.Stdin)
		if err != nil {
			slog.Error(fmt.Sprintf("unable to read from stdin: %s", err.Error()))
			os.Exit(1)
		}
		if len(stdin) > 0 {
			text = string(stdin)
		}
	}

	if text == "" {
		slog.Error("no text to copy: provide text either as an argument or via stdin")
		os.Exit(1)
	}

	c := client.New(socketFile)
	if err := c.Copy(text); err != nil {
		slog.Error(fmt.Sprintf("unable to copy text to server clipboard: %s", err.Error()))
		os.Exit(1)
	}
}
