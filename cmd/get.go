package cmd

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/bry-guy/orangeade/client"
)

var getCmd = &cobra.Command{
	Use:     "get [dest]",
	Aliases: []string{"pull", "paste-file"},
	Short:   "Save the file or screenshot currently on the server clipboard locally.",
	Long:    `Fetch the file (Cmd+C in Finder) or screenshot image currently on the local orangeade server clipboard and save it to dest (defaults to current directory).`,
	Args:    cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		dest := "."
		if len(args) == 1 {
			dest = args[0]
		}
		runGet(dest)
	},
}

func init() {
	rootCmd.AddCommand(getCmd)
}

func runGet(dest string) {
	c := client.New(socketFile)
	name, data, err := c.PasteFile()
	if err != nil {
		slog.Error(fmt.Sprintf("unable to fetch clipboard file: %s", err.Error()))
		os.Exit(1)
	}

	target := dest
	if info, err := os.Stat(dest); err == nil && info.IsDir() {
		target = filepath.Join(dest, name)
	} else if len(dest) > 0 && os.IsPathSeparator(dest[len(dest)-1]) {
		if err := os.MkdirAll(dest, 0o755); err != nil {
			slog.Error(fmt.Sprintf("unable to create destination directory: %s", err.Error()))
			os.Exit(1)
		}
		target = filepath.Join(dest, name)
	}

	if err := os.WriteFile(target, data, 0o600); err != nil {
		slog.Error(fmt.Sprintf("unable to write %q: %s", target, err.Error()))
		os.Exit(1)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		abs = target
	}
	_, _ = fmt.Println(abs)
}
