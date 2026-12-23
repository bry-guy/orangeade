package client

import (
	"net"
	"path/filepath"
	"testing"

	"github.com/bry-guy/orangeade/server"
)

func startEchoPasteListener(t *testing.T, network, addr, reply string) net.Listener {
	t.Helper()
	ln, err := net.Listen(network, addr)
	if err != nil {
		t.Fatalf("listen %s %s: %v", network, addr, err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				req := &server.ClientRequest{}
				if _, err := req.Read(c); err != nil {
					return
				}
				resp := server.ServerResponse{Status: server.ResponseStatusOK, Data: reply}
				_, _ = c.Write(resp.Bytes())
			}(conn)
		}
	}()
	return ln
}

func TestClientTCPDirect(t *testing.T) {
	ln := startEchoPasteListener(t, "tcp", "127.0.0.1:0", "from-tcp")
	c := New("tcp://" + ln.Addr().String())
	got, err := c.Paste()
	if err != nil {
		t.Fatalf("Paste over TCP failed: %v", err)
	}
	if got != "from-tcp" {
		t.Fatalf("got %q, want %q", got, "from-tcp")
	}
}

func TestClientFallbackToTCPWhenUnixMissing(t *testing.T) {
	ln := startEchoPasteListener(t, "tcp", "127.0.0.1:0", "fallback-tcp")
	missingUnix := filepath.Join(t.TempDir(), "missing.sock")
	c := NewWithFallback(missingUnix, "tcp://"+ln.Addr().String())
	got, err := c.Paste()
	if err != nil {
		t.Fatalf("Paste with TCP fallback failed: %v", err)
	}
	if got != "fallback-tcp" {
		t.Fatalf("got %q, want %q", got, "fallback-tcp")
	}
}

func TestClientExplicitDoesNotFallback(t *testing.T) {
	missingUnix := filepath.Join(t.TempDir(), "missing.sock")
	c := New(missingUnix)
	if _, err := c.Paste(); err == nil {
		t.Fatal("expected error for missing explicit socket")
	}
}
