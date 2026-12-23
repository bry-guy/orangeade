package cmd

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bry-guy/orangeade/client"
)

var (
	pasteListTypes bool
	pasteMIMEType  string
)

var pasteCmd = &cobra.Command{
	Use:   "paste",
	Short: "Paste text or MIME data from server clipboard.",
	Long:  `Read clipboard contents (text, MIME types, or binary image data) from the remote orangeade server.`,
	Run: func(cmd *cobra.Command, args []string) {
		if pasteListTypes {
			runPasteTypes()
			return
		}
		if pasteMIMEType != "" && !isTextTarget(pasteMIMEType) {
			runPasteMIME(pasteMIMEType)
			return
		}
		runPaste()
	},
}

func init() {
	pasteCmd.Flags().BoolVarP(&pasteListTypes, "list-types", "l", false, "list available clipboard MIME types")
	pasteCmd.Flags().StringVarP(&pasteMIMEType, "type", "t", "", "request a specific MIME type (e.g. image/png)")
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

func runPasteTypes() {
	c := client.New(socketFile)
	types, err := c.PasteTypes()
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	if len(types) > 0 {
		_, _ = fmt.Println(strings.Join(types, "\n"))
	}
}

func runPasteMIME(mimeType string) {
	c := client.New(socketFile)
	data, err := c.PasteMIME(mimeType)
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	if _, err := os.Stdout.Write(data); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}
