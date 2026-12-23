//go:build !darwin

package server

import (
	"errors"
	"fmt"
	"strings"

	"github.com/atotto/clipboard"
)

type SystemClipboard struct{}

func (SystemClipboard) ReadAll() (string, error) {
	return clipboard.ReadAll()
}

func (SystemClipboard) WriteAll(text string) error {
	return clipboard.WriteAll(text)
}

func (c SystemClipboard) ReadTypes() ([]string, error) {
	text, err := c.ReadAll()
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, nil
	}
	return []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain"}, nil
}

func (c SystemClipboard) ReadMIME(mimeType string) ([]byte, error) {
	base := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	if base == "" || base == "text/plain" || base == "text" || base == "utf8_string" || base == "string" {
		text, err := c.ReadAll()
		if err != nil {
			return nil, err
		}
		return []byte(text), nil
	}
	return nil, fmt.Errorf("clipboard MIME %q is not supported on this platform", base)
}

func (SystemClipboard) ReadFile() (string, []byte, error) {
	return "", nil, errors.New("file clipboard pull is not supported on this platform")
}
