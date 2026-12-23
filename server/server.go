package server

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

type Command byte
type ResponseStatus byte

const (
	CommandCopy Command = iota
	CommandPaste
	CommandOpen
	CommandPasteTypes
	CommandPasteMIME
	CommandPasteFile
)

const (
	ResponseStatusOK ResponseStatus = iota
	ResponseStatusErrInternalErr
	ResponseStatusErrSizeMismatch
	ResponseStatusErrClipboardWriteErr
	ResponseStatusErrClipboardReadErr
	ResponseStatusErrInvalidCommand
	ResponseStatusErrBadRequest
	ResponseStatusErrOpenErr
	ResponseStatusErrForbiddenURL
	ResponseStatusErrNoData
)

const (
	DefaultMaxPayloadBytes = 32 * 1024 * 1024
	MaxOpenURLLength       = 8192
)

var ResponseStatusMessages = map[ResponseStatus]string{
	ResponseStatusOK:                   "OK",
	ResponseStatusErrInternalErr:       "Internal server error",
	ResponseStatusErrSizeMismatch:      "Size mismatch",
	ResponseStatusErrClipboardWriteErr: "Failed to write to clipboard",
	ResponseStatusErrClipboardReadErr:  "Failed to read from clipboard",
	ResponseStatusErrInvalidCommand:    "Invalid command",
	ResponseStatusErrBadRequest:        "Bad request",
	ResponseStatusErrOpenErr:           "Failed to open URL",
	ResponseStatusErrForbiddenURL:      "Forbidden URL",
	ResponseStatusErrNoData:            "No clipboard data",
}

type Clipboard interface {
	ReadAll() (string, error)
	WriteAll(text string) error
	ReadTypes() ([]string, error)
	ReadMIME(mimeType string) ([]byte, error)
	ReadFile() (name string, data []byte, err error)
}

type Opener interface {
	Open(rawURL string) error
}

type SystemOpener struct{}

func (SystemOpener) Open(rawURL string) error {
	validated, err := ValidateOpenURL(rawURL)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("/usr/bin/open", validated)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", validated)
	default:
		cmd = exec.Command("xdg-open", validated)
	}
	return cmd.Run()
}

func ValidateOpenURL(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("URL must not be empty")
	}
	if len(raw) > MaxOpenURLLength {
		return "", fmt.Errorf("URL exceeds maximum length of %d bytes", MaxOpenURLLength)
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return "", errors.New("URL must not contain control characters")
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("disallowed URL scheme %q: only http and https are allowed", parsed.Scheme)
	}
	if parsed.Hostname() == "" {
		return "", errors.New("URL must include a hostname")
	}
	if parsed.User != nil {
		return "", errors.New("URL must not contain embedded userinfo")
	}
	return raw, nil
}

func SanitizeFilename(name string) (string, error) {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." || strings.ContainsAny(base, "/\\\x00") {
		return "", fmt.Errorf("invalid filename %q", name)
	}
	return base, nil
}

type ClientRequest struct {
	Command Command
	Data    string
}

func (c *ClientRequest) Bytes() []byte {
	buf := make([]byte, 9+len(c.Data))
	buf[0] = byte(c.Command)
	binary.BigEndian.PutUint64(buf[1:9], uint64(len(c.Data)))
	copy(buf[9:], c.Data)
	return buf
}

func (c *ClientRequest) Read(conn net.Conn) (ResponseStatus, error) {
	return c.ReadWithLimit(conn, DefaultMaxPayloadBytes)
}

func (c *ClientRequest) ReadWithLimit(conn net.Conn, maxPayload uint64) (ResponseStatus, error) {
	buf := make([]byte, 9)
	if _, err := io.ReadFull(conn, buf); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return ResponseStatusErrBadRequest, fmt.Errorf("invalid header: %w", err)
		}
		return ResponseStatusErrInternalErr, fmt.Errorf("failed to read header: %w", err)
	}

	c.Command = Command(buf[0])
	size := binary.BigEndian.Uint64(buf[1:9])

	switch c.Command {
	case CommandCopy, CommandPaste, CommandOpen, CommandPasteTypes, CommandPasteMIME, CommandPasteFile:
	default:
		return ResponseStatusErrInvalidCommand, fmt.Errorf("invalid command: %d", c.Command)
	}

	if (c.Command == CommandPaste || c.Command == CommandPasteTypes || c.Command == CommandPasteFile) && size > 0 {
		return ResponseStatusErrBadRequest, fmt.Errorf("client sent %d bytes for command %d, expected 0", size, c.Command)
	}

	if maxPayload > 0 && size > maxPayload {
		return ResponseStatusErrBadRequest, fmt.Errorf("payload size %d exceeds limit %d", size, maxPayload)
	}

	if size > 0 {
		data := make([]byte, size)
		if _, err := io.ReadFull(conn, data); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
				return ResponseStatusErrSizeMismatch, fmt.Errorf("truncated payload: %w", err)
			}
			return ResponseStatusErrInternalErr, fmt.Errorf("failed to read payload: %w", err)
		}
		c.Data = string(data)
	} else {
		c.Data = ""
	}

	return ResponseStatusOK, nil
}

type ServerResponse struct {
	Status ResponseStatus
	Data   string
}

func (r *ServerResponse) Bytes() []byte {
	buf := make([]byte, 9+len(r.Data))
	buf[0] = byte(r.Status)
	binary.BigEndian.PutUint64(buf[1:9], uint64(len(r.Data)))
	copy(buf[9:], r.Data)
	return buf
}

func (r *ServerResponse) Read(conn net.Conn) error {
	return r.ReadWithLimit(conn, DefaultMaxPayloadBytes)
}

func (r *ServerResponse) ReadWithLimit(conn net.Conn, maxPayload uint64) error {
	buf := make([]byte, 9)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return fmt.Errorf("failed to read response header: %w", err)
	}

	r.Status = ResponseStatus(buf[0])
	size := binary.BigEndian.Uint64(buf[1:9])

	if maxPayload > 0 && size > maxPayload {
		return fmt.Errorf("response size %d exceeds limit %d", size, maxPayload)
	}

	if size == 0 {
		r.Data = ""
		return nil
	}

	dataBuf := make([]byte, size)
	if _, err := io.ReadFull(conn, dataBuf); err != nil {
		return fmt.Errorf("failed to read response payload: %w", err)
	}

	r.Data = string(dataBuf)
	return nil
}

type Config struct {
	SocketFile      string
	Clipboard       Clipboard
	Opener          Opener
	MaxPayloadBytes uint64
}

type Server struct {
	socketFile      string
	clipboard       Clipboard
	opener          Opener
	maxPayloadBytes uint64
}

func New(cfg Config) *Server {
	cb := cfg.Clipboard
	if cb == nil {
		cb = SystemClipboard{}
	}
	op := cfg.Opener
	if op == nil {
		op = SystemOpener{}
	}
	limit := cfg.MaxPayloadBytes
	if limit == 0 {
		limit = DefaultMaxPayloadBytes
	}
	return &Server{
		socketFile:      cfg.SocketFile,
		clipboard:       cb,
		opener:          op,
		maxPayloadBytes: limit,
	}
}

func Serve(socketFile string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return New(Config{SocketFile: socketFile}).ListenAndServe(ctx)
}

func prepareSocketPath(socketFile string) error {
	if dir := filepath.Dir(socketFile); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("unable to create socket directory %q: %w", dir, err)
		}
	}
	info, err := os.Lstat(socketFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("unable to stat socket %q: %w", socketFile, err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("path %q exists and is not a unix socket", socketFile)
	}
	conn, err := net.DialTimeout("unix", socketFile, 250*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("socket %q is already in use by an active server", socketFile)
	}
	if err := os.Remove(socketFile); err != nil {
		return fmt.Errorf("unable to remove stale socket %q: %w", socketFile, err)
	}
	return nil
}

func (s *Server) ListenAndServe(ctx context.Context) error {
	if err := prepareSocketPath(s.socketFile); err != nil {
		return err
	}

	listener, err := net.Listen("unix", s.socketFile)
	if err != nil {
		return fmt.Errorf("unable to listen on unix socket '%s': %w", s.socketFile, err)
	}
	if err := os.Chmod(s.socketFile, 0o600); err != nil {
		_ = listener.Close()
		_ = os.Remove(s.socketFile)
		return fmt.Errorf("unable to set socket permissions on '%s': %w", s.socketFile, err)
	}

	defer func() {
		_ = listener.Close()
		_ = os.Remove(s.socketFile)
	}()

	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	slog.Info(fmt.Sprintf("Server listening on '%s'", s.socketFile))

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			slog.Error(fmt.Sprintf("Failed to accept connection: %s", err))
			continue
		}

		if err := conn.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
			slog.Error(fmt.Sprintf("Failed to set deadline on connection: %s", err))
			_ = conn.Close()
			continue
		}

		go s.handleRequest(conn)
	}
}

func writeResponse(conn net.Conn, status ResponseStatus, data string) {
	resp := &ServerResponse{Status: status, Data: data}
	if _, err := conn.Write(resp.Bytes()); err != nil {
		slog.Error(fmt.Sprintf("Failed to write response: %s", err))
	}
}

func (s *Server) handleRequest(conn net.Conn) {
	defer func() {
		_ = conn.Close()
	}()

	request := &ClientRequest{}
	responseStatus, err := request.ReadWithLimit(conn, s.maxPayloadBytes)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return
		}
		slog.Error(err.Error())
		writeResponse(conn, responseStatus, err.Error())
		return
	}

	switch request.Command {
	case CommandCopy:
		if err := s.clipboard.WriteAll(request.Data); err != nil {
			errMsg := fmt.Sprintf("Failed to write to clipboard: %s", err)
			slog.Error(errMsg)
			writeResponse(conn, ResponseStatusErrClipboardWriteErr, errMsg)
			return
		}
		writeResponse(conn, ResponseStatusOK, "")
		slog.Info(fmt.Sprintf("Copied %d bytes to clipboard", len(request.Data)))

	case CommandPaste:
		text, err := s.clipboard.ReadAll()
		if err != nil {
			errMsg := fmt.Sprintf("Failed to read from clipboard: %s", err)
			slog.Error(errMsg)
			writeResponse(conn, ResponseStatusErrClipboardReadErr, errMsg)
			return
		}
		writeResponse(conn, ResponseStatusOK, text)
		slog.Info(fmt.Sprintf("Pasted %d bytes from clipboard", len(text)))

	case CommandOpen:
		validated, err := ValidateOpenURL(request.Data)
		if err != nil {
			slog.Warn(fmt.Sprintf("Rejected open request: %s", err))
			writeResponse(conn, ResponseStatusErrForbiddenURL, err.Error())
			return
		}
		if err := s.opener.Open(validated); err != nil {
			errMsg := fmt.Sprintf("Failed to open URL: %s", err)
			slog.Error(errMsg)
			writeResponse(conn, ResponseStatusErrOpenErr, errMsg)
			return
		}
		writeResponse(conn, ResponseStatusOK, "")
		slog.Info(fmt.Sprintf("Opened URL: %s", validated))

	case CommandPasteTypes:
		types, err := s.clipboard.ReadTypes()
		if err != nil {
			errMsg := fmt.Sprintf("Failed to list clipboard types: %s", err)
			slog.Error(errMsg)
			writeResponse(conn, ResponseStatusErrClipboardReadErr, errMsg)
			return
		}
		writeResponse(conn, ResponseStatusOK, strings.Join(types, "\n"))

	case CommandPasteMIME:
		data, err := s.clipboard.ReadMIME(request.Data)
		if err != nil {
			slog.Debug(fmt.Sprintf("Clipboard MIME %q unavailable: %s", request.Data, err))
			writeResponse(conn, ResponseStatusErrNoData, err.Error())
			return
		}
		if uint64(len(data)) > s.maxPayloadBytes {
			writeResponse(conn, ResponseStatusErrBadRequest, "clipboard payload exceeds limit")
			return
		}
		writeResponse(conn, ResponseStatusOK, string(data))
		slog.Info(fmt.Sprintf("Pasted %d bytes (%s) from clipboard", len(data), request.Data))

	case CommandPasteFile:
		name, data, err := s.clipboard.ReadFile()
		if err != nil {
			writeResponse(conn, ResponseStatusErrNoData, err.Error())
			return
		}
		safeName, err := SanitizeFilename(name)
		if err != nil {
			writeResponse(conn, ResponseStatusErrBadRequest, err.Error())
			return
		}
		payload := make([]byte, len(safeName)+1+len(data))
		copy(payload, safeName)
		payload[len(safeName)] = 0
		copy(payload[len(safeName)+1:], data)
		if uint64(len(payload)) > s.maxPayloadBytes {
			writeResponse(conn, ResponseStatusErrBadRequest, "file exceeds payload limit")
			return
		}
		writeResponse(conn, ResponseStatusOK, string(payload))
		slog.Info(fmt.Sprintf("Sent clipboard file %q (%d bytes)", safeName, len(data)))
	}
}
