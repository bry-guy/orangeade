package cmd

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lmittmann/tint"
	"github.com/spf13/cobra"

	"github.com/bry-guy/orangeade/client"
)

var (
	socketFile     string
	socketExplicit bool
	verbose        bool
)

var rootCmd = &cobra.Command{
	Use:   "orangeade",
	Short: "Remote clipboard (text, images, files) and browser URL opener over SSH Unix sockets.",
	Long:  `Share clipboard text/images/files and open http(s) URLs from remote SSH hosts over a forwarded Unix socket.`,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		configureLogging(verbose || cmd.Name() == "server")
	},
	Run: func(cmd *cobra.Command, args []string) {
		_ = cmd.Help()
	},
}

func configureLogging(infoOrDebug bool) {
	level := slog.LevelWarn
	if verbose {
		level = slog.LevelDebug
	} else if infoOrDebug {
		level = slog.LevelInfo
	}
	slog.SetDefault(slog.New(
		tint.NewHandler(os.Stderr, &tint.Options{
			Level:      level,
			TimeFormat: time.Kitchen,
		}),
	))
}

func DefaultSocketPath() string {
	if env := strings.TrimSpace(os.Getenv("ORANGEADE_SOCKET")); env != "" {
		return env
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.TempDir(), "orangeade.sock")
	}
	return "/tmp/orangeade.sock"
}

type aliasDispatch struct {
	action   string
	args     []string
	socket   string
	mimeType string
}

func parseAliasInvocation(argv0 string, args []string) (aliasDispatch, bool) {
	base := strings.TrimSuffix(filepath.Base(argv0), ".exe")
	switch base {
	case "xdg-open":
		sock, rest := extractSocketFlag(args)
		return aliasDispatch{action: "open", args: rest, socket: sock}, true
	case "pbcopy", "wl-copy":
		sock, rest := extractSocketFlag(args)
		return aliasDispatch{action: "copy", args: rest, socket: sock}, true
	case "pbpaste":
		sock, rest := extractSocketFlag(args)
		return aliasDispatch{action: "paste", args: rest, socket: sock}, true
	case "wl-paste":
		sock, rest := extractSocketFlag(args)
		listTypes := false
		mimeType := ""
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch {
			case a == "-l" || a == "--list-types":
				listTypes = true
			case (a == "-t" || a == "--type") && i+1 < len(rest):
				mimeType = rest[i+1]
				i++
			case strings.HasPrefix(a, "--type="):
				mimeType = strings.TrimPrefix(a, "--type=")
			}
		}
		if listTypes {
			return aliasDispatch{action: "paste-types", socket: sock}, true
		}
		if mimeType != "" && !isTextTarget(mimeType) {
			return aliasDispatch{action: "paste-mime", mimeType: mimeType, socket: sock}, true
		}
		return aliasDispatch{action: "paste", socket: sock}, true
	case "xclip":
		sock, rest := extractSocketFlag(args)
		pasteMode := false
		target := ""
		var positional []string
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch a {
			case "-o", "-out":
				pasteMode = true
			case "-t", "-target":
				if i+1 < len(rest) {
					target = rest[i+1]
					i++
				}
			case "-i", "-in", "-rmlastnl", "-quiet", "-silent", "-verbose", "-f", "-filter", "-r":
			case "-selection", "-sel", "-l", "-loops", "-d", "-display":
				if i+1 < len(rest) {
					i++
				}
			default:
				if !strings.HasPrefix(a, "-") {
					positional = append(positional, a)
				}
			}
		}
		if pasteMode {
			if strings.EqualFold(target, "TARGETS") {
				return aliasDispatch{action: "paste-types", socket: sock}, true
			}
			if target != "" && !isTextTarget(target) {
				return aliasDispatch{action: "paste-mime", mimeType: target, socket: sock}, true
			}
			return aliasDispatch{action: "paste", socket: sock}, true
		}
		return aliasDispatch{action: "copy", args: positional, socket: sock}, true
	default:
		return aliasDispatch{}, false
	}
}

func isTextTarget(target string) bool {
	base := strings.ToLower(strings.TrimSpace(strings.Split(target, ";")[0]))
	return base == "text" || base == "text/plain" || base == "utf8_string" || base == "string"
}

func extractSocketFlag(args []string) (string, []string) {
	sock := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--socket" && i+1 < len(args) {
			sock = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--socket=") {
			sock = strings.TrimPrefix(a, "--socket=")
			continue
		}
		rest = append(rest, a)
	}
	return sock, rest
}

func Execute() {
	if dispatch, ok := parseAliasInvocation(os.Args[0], os.Args[1:]); ok {
		socketFile = dispatch.socket
		initConfig()
		switch dispatch.action {
		case "copy":
			runCopy(strings.Join(dispatch.args, " "))
		case "paste":
			runPaste()
		case "paste-types":
			runPasteTypes()
		case "paste-mime":
			runPasteMIME(dispatch.mimeType)
		case "open":
			if len(dispatch.args) == 0 {
				slog.Error("no URL provided")
				os.Exit(1)
			}
			runOpen(dispatch.args[0])
		}
		return
	}

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func SetVersionInfo(version, commit, commitDate, goVersion string) {
	rootCmd.Version = fmt.Sprintf("%s built from commit %s (%s) [%s]", version, commit, commitDate, goVersion)
}

func init() {
	rootCmd.PersistentFlags().StringVar(&socketFile, "socket", "", "socket path or tcp://host:port (default is $ORANGEADE_SOCKET, /tmp/orangeade.sock, or tcp://127.0.0.1:2489)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable debug logging")
	cobra.OnInitialize(initConfig)
}

func initConfig() {
	if socketFile != "" {
		socketExplicit = true
		return
	}
	if env := strings.TrimSpace(os.Getenv("ORANGEADE_SOCKET")); env != "" {
		socketFile = env
		socketExplicit = true
		return
	}
	socketFile = DefaultSocketPath()
	socketExplicit = false
}

func newClient() *client.Client {
	if socketExplicit {
		return client.New(socketFile)
	}
	return client.NewWithFallback(socketFile, client.DefaultTCPAddr)
}
