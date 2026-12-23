package client

import (
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/bry-guy/orangeade/server"
)

const DefaultTCPAddr = "tcp://127.0.0.1:2489"

type dialTarget struct {
	network string
	address string
}

type Client struct {
	targets []dialTarget
}

func parseTarget(raw string) dialTarget {
	if addr, ok := strings.CutPrefix(raw, "tcp://"); ok {
		return dialTarget{network: "tcp", address: addr}
	}
	return dialTarget{network: "unix", address: raw}
}

func New(socketFile string) *Client {
	return &Client{
		targets: []dialTarget{parseTarget(socketFile)},
	}
}

func NewWithFallback(primary, fallback string) *Client {
	targets := []dialTarget{parseTarget(primary)}
	if fallback != "" && fallback != primary {
		targets = append(targets, parseTarget(fallback))
	}
	return &Client{
		targets: targets,
	}
}

func (c *Client) dial() (net.Conn, error) {
	var errs []string
	for _, t := range c.targets {
		conn, err := net.DialTimeout(t.network, t.address, 5*time.Second)
		if err == nil {
			return conn, nil
		}
		errs = append(errs, fmt.Sprintf("%s %q (%v)", t.network, t.address, err))
	}
	return nil, fmt.Errorf("unable to connect to %s", strings.Join(errs, " or "))
}

func (c *Client) send(cmd server.Command, data string) (*server.ServerResponse, error) {
	conn, err := c.dial()
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = conn.Close()
	}()

	if err := conn.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return nil, fmt.Errorf("failed to set deadline on connection: %w", err)
	}

	req := server.ClientRequest{Command: cmd, Data: data}
	if _, err := conn.Write(req.Bytes()); err != nil {
		return nil, fmt.Errorf("failed to write request: %w", err)
	}

	resp := &server.ServerResponse{}
	if err := resp.Read(conn); err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.Status != server.ResponseStatusOK {
		label := server.ResponseStatusMessages[resp.Status]
		if label == "" {
			label = fmt.Sprintf("status %d", resp.Status)
		}
		if resp.Data != "" {
			return nil, fmt.Errorf("%s: %s", label, resp.Data)
		}
		return nil, fmt.Errorf("%s", label)
	}

	return resp, nil
}

func (c *Client) Paste() (string, error) {
	slog.Debug("Requesting paste from server")
	resp, err := c.send(server.CommandPaste, "")
	if err != nil {
		return "", err
	}
	return resp.Data, nil
}

func (c *Client) PasteTypes() ([]string, error) {
	resp, err := c.send(server.CommandPasteTypes, "")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(resp.Data) == "" {
		return nil, nil
	}
	var out []string
	for _, line := range strings.Split(resp.Data, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out, nil
}

func (c *Client) PasteMIME(mimeType string) ([]byte, error) {
	resp, err := c.send(server.CommandPasteMIME, mimeType)
	if err != nil {
		return nil, err
	}
	return []byte(resp.Data), nil
}

func (c *Client) PasteFile() (string, []byte, error) {
	resp, err := c.send(server.CommandPasteFile, "")
	if err != nil {
		return "", nil, err
	}
	idx := strings.IndexByte(resp.Data, 0)
	if idx <= 0 {
		return "", nil, fmt.Errorf("malformed file payload from server")
	}
	name, err := server.SanitizeFilename(resp.Data[:idx])
	if err != nil {
		return "", nil, err
	}
	return name, []byte(resp.Data[idx+1:]), nil
}

func (c *Client) Copy(text string) error {
	slog.Debug(fmt.Sprintf("Sending %d bytes to clipboard", len(text)))
	_, err := c.send(server.CommandCopy, text)
	return err
}

func (c *Client) Open(rawURL string) error {
	slog.Debug(fmt.Sprintf("Requesting server to open URL: %s", rawURL))
	_, err := c.send(server.CommandOpen, rawURL)
	return err
}
