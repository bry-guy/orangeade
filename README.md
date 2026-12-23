# Orangeade

Remote clipboard (`copy` / `paste`) and browser URL opening (`open` / `xdg-open`) over a forwarded SSH Unix socket.

Forked from [`drewsilcock/limeade`](https://github.com/drewsilcock/limeade) (originally inspired by [`lemonade-command/lemonade`](https://github.com/lemonade-command/lemonade)).

## Improvements over `limeade`

- Adds `orangeade open <url>` with a strict server-side allowlist (`http://` and `https://` only, non-empty host, no embedded credentials, no control characters) so remote tools (`xdg-open`, `gh auth login`, `pi auth login`, Neovim `gx`) open links in your local browser safely.
- Fixes `copy` via stdin over SSH and large-payload reads (`io.ReadFull` + 16 MiB cap).
- Uses a predictable default Unix socket (`/tmp/orangeade.sock` on both macOS and Linux, overridable via `ORANGEADE_SOCKET` or `--socket`), sets `0600` permissions, and safely cleans stale sockets on restart without stomping an active server.
- Supports symlink aliases: `xdg-open`, `pbcopy`, `pbpaste`, `wl-copy`, `wl-paste`, `xclip`, and `lemonade`.

## Usage

Run the server on your local machine (e.g. via a macOS LaunchAgent):

```sh
orangeade server
```

Forward `/tmp/orangeade.sock` in `~/.ssh/config` (and set `StreamLocalBindUnlink yes` in the remote `sshd_config`):

```sshconfig
Host tau
  RemoteForward /tmp/orangeade.sock /tmp/orangeade.sock
  ExitOnForwardFailure no
```

On the remote Linux host, symlink `orangeade` into `~/.local/bin`:

```sh
for name in xdg-open pbcopy pbpaste xclip lemonade; do
  ln -sf ~/.local/bin/orangeade ~/.local/bin/$name
done
```

Then from any SSH or Herdr shell on the remote host:

```sh
echo "hello" | pbcopy
pbpaste
xdg-open https://example.com
```
