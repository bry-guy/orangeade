package client

import (
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/bry-guy/orangeade/server"
)

type Client struct {
	socketFile string
}

func New(socketFile string) *Client {
	return &Client{
		socketFile: socketFile,
	}
}

func (c *Client) send(cmd server.Command, data string) (*server.ServerResponse, error) {
	conn, err := net.DialTimeout("unix", c.socketFile, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("unable to connect to socket %q: %w", c.socketFile, err)
	}
	defer func() {
		_ = conn.Close()
	}()

	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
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
