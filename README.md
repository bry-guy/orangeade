# Orangeade

Remote clipboard (text, images/screenshots, and files) and browser URL opening (`open` / `xdg-open`) over a forwarded SSH Unix socket.

Forked from [`drewsilcock/limeade`](https://github.com/drewsilcock/limeade) (originally inspired by [`lemonade-command/lemonade`](https://github.com/lemonade-command/lemonade)).

## Features

- **Remote browser URL opening (`orangeade open <url>`, symlinked as `xdg-open`):** strict server-side allowlist (`http://` and `https://` only, non-empty host, no embedded credentials, no control characters).
- **Remote clipboard text (`copy` / `paste`):** fixes stdin copy over SSH and large payloads (`io.ReadFull`, 32 MiB cap).
- **Remote clipboard images & screenshots (`paste --list-types` / `paste --type image/png`, plus `xclip -t TARGETS -o` / `xclip -t image/png -o` and `wl-paste` aliases):** lets tools like `pi` paste macOS screenshots (`Cmd+Ctrl+Shift+4`) or copied image files directly over SSH with `Ctrl+V`.
- **Remote file pull (`orangeade get [dest]`):** `Cmd+C` any file in Finder (or copy a screenshot) on macOS, then run `orangeade get` on the remote host to save it locally (filename sanitized, 32 MiB cap).
- **Predictable socket:** defaults to `/tmp/orangeade.sock` on both macOS and Linux (overridable via `ORANGEADE_SOCKET` or `--socket`), mode `0600`, with safe stale-socket cleanup.
- **Drop-in aliases:** `xdg-open`, `pbcopy`, `pbpaste`, `xclip`, `wl-copy`, `wl-paste`, and `lemonade`.

## Usage

Run the server on your Mac (e.g. via LaunchAgent):

```sh
orangeade server
```

Forward remote loopback TCP port `2489` to your Mac's `0600` Unix socket in `~/.ssh/config` (recommended when multiple SSH / Herdr sessions connect concurrently, since additional connections never clobber the active listener and the kernel frees the port immediately on disconnect):

```sshconfig
Host tau
  RemoteForward 127.0.0.1:2489 /tmp/orangeade.sock
  ExitOnForwardFailure no
  LogLevel ERROR
```

Direct Unix socket forwarding (`RemoteForward /tmp/orangeade.sock /tmp/orangeade.sock`) also works — by default the client tries `/tmp/orangeade.sock` first and automatically falls back to `tcp://127.0.0.1:2489`.

On the remote Linux host, symlink `orangeade` into `~/.local/bin`:

```sh
for name in xdg-open pbcopy pbpaste xclip wl-copy wl-paste lemonade; do
  ln -sf ~/.local/bin/orangeade ~/.local/bin/$name
done
```

Then from any SSH or Herdr shell on the remote host:

```sh
echo "hello" | pbcopy
pbpaste
xdg-open https://example.com
orangeade get              # saves Cmd+C Finder file or clipboard screenshot into current dir
```
