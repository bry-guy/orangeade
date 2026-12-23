package server_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bry-guy/orangeade/client"
	"github.com/bry-guy/orangeade/server"
)

type memoryClipboard struct {
	mu   sync.Mutex
	text string
}

func (m *memoryClipboard) ReadAll() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.text, nil
}

func (m *memoryClipboard) WriteAll(text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.text = text
	return nil
}

type mockOpener struct {
	mu     sync.Mutex
	opened []string
}

func (m *mockOpener) Open(rawURL string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.opened = append(m.opened, rawURL)
	return nil
}

func (m *mockOpener) URLs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.opened))
	copy(out, m.opened)
	return out
}

func startTestServer(t *testing.T, sock string, cb server.Clipboard, op server.Opener) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	srv := server.New(server.Config{
		SocketFile: sock,
		Clipboard:  cb,
		Opener:     op,
	})
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe(ctx)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("unix", sock, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			t.Cleanup(func() {
				cancel()
				select {
				case err := <-errCh:
					if err != nil {
						t.Errorf("server exited with error: %v", err)
					}
				case <-time.After(2 * time.Second):
					t.Errorf("server did not shut down cleanly")
				}
			})
			return cancel
		}
		time.Sleep(15 * time.Millisecond)
	}
	cancel()
	t.Fatalf("server failed to start on %s", sock)
	return cancel
}

func TestValidateOpenURL(t *testing.T) {
	valid := []string{
		"https://pi.bry-guy.net",
		"http://localhost:8080/callback?code=abc&state=123#frag",
		"HTTPS://accounts.google.com/o/oauth2/v2/auth?client_id=x&redirect_uri=http%3A%2F%2F127.0.0.1%3A9999",
	}
	for _, raw := range valid {
		got, err := server.ValidateOpenURL(raw)
		if err != nil {
			t.Fatalf("expected valid URL %q, got error: %v", raw, err)
		}
		if got != raw {
			t.Fatalf("expected exact URL %q, got %q", raw, got)
		}
	}

	invalid := []string{
		"",
		"/etc/passwd",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ssh://root@example.com",
		"vscode://file/etc/passwd",
		"mailto:user@example.com",
		"https://",
		"https://user:pass@example.com",
		"https://example.com/\nfoo",
		"https://example.com/" + strings.Repeat("a", server.MaxOpenURLLength),
	}
	for _, raw := range invalid {
		if _, err := server.ValidateOpenURL(raw); err == nil {
			t.Fatalf("expected error for disallowed URL %q", raw)
		}
	}
}

func shortTempDir(t *testing.T) string {
	t.Helper()
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "oa-*")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestCopyPasteAndOpenRoundTrip(t *testing.T) {
	dir := shortTempDir(t)
	sock := filepath.Join(dir, "orangeade.sock")
	cb := &memoryClipboard{}
	op := &mockOpener{}
	startTestServer(t, sock, cb, op)

	info, err := os.Stat(sock)
	if err != nil {
		t.Fatalf("stat socket: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected socket perm 0600, got %04o", perm)
	}

	c := client.New(sock)

	large := strings.Repeat("hello-orangeade-payload-0123456789\n", 8000)
	if err := c.Copy(large); err != nil {
		t.Fatalf("Copy failed: %v", err)
	}
	got, err := c.Paste()
	if err != nil {
		t.Fatalf("Paste failed: %v", err)
	}
	if got != large {
		t.Fatalf("Paste mismatch: got %d bytes, want %d bytes", len(got), len(large))
	}

	oauthURL := "https://github.com/login/device?user_code=ABCD-1234"
	if err := c.Open(oauthURL); err != nil {
		t.Fatalf("Open valid URL failed: %v", err)
	}
	if urls := op.URLs(); len(urls) != 1 || urls[0] != oauthURL {
		t.Fatalf("expected opener called with %q, got %v", oauthURL, urls)
	}

	if err := c.Open("file:///etc/passwd"); err == nil {
		t.Fatalf("expected Open file:// to be rejected")
	}
	if urls := op.URLs(); len(urls) != 1 {
		t.Fatalf("disallowed URL must not invoke opener, got %v", urls)
	}
}

func TestStaleAndActiveSocketHandling(t *testing.T) {
	dir := shortTempDir(t)
	sock := filepath.Join(dir, "orangeade.sock")

	staleListener, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("create stale socket: %v", err)
	}
	if ul, ok := staleListener.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	_ = staleListener.Close()

	cb := &memoryClipboard{}
	op := &mockOpener{}
	startTestServer(t, sock, cb, op)

	second := server.New(server.Config{SocketFile: sock, Clipboard: cb, Opener: op})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := second.ListenAndServe(ctx); err == nil {
		t.Fatalf("expected second server on active socket to fail")
	}
}
