//go:build darwin

package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

func runJXA(script string, args ...string) (string, error) {
	cmdArgs := append([]string{"-l", "JavaScript", "-e", script, "--"}, args...)
	out, err := exec.Command("/usr/bin/osascript", cmdArgs...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func mimeForImageExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return ""
	}
}

func (SystemClipboard) ReadTypes() ([]string, error) {
	const script = `
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
const rawTypes = pb.types ? ObjC.unwrap(pb.types).map(t => ObjC.unwrap(t)) : [];
const furl = pb.stringForType("public.file-url");
const filePath = furl ? ObjC.unwrap($.NSURL.URLWithString(furl).path) : "";
JSON.stringify({ types: rawTypes, filePath });
`
	raw, err := runJXA(script)
	if err != nil {
		return nil, fmt.Errorf("inspect macOS pasteboard: %w", err)
	}
	var res struct {
		Types    []string `json:"types"`
		FilePath string   `json:"filePath"`
	}
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return nil, fmt.Errorf("parse pasteboard metadata: %w", err)
	}

	seen := map[string]bool{}
	var out []string
	add := func(m string) {
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}

	typeSet := map[string]bool{}
	for _, t := range res.Types {
		typeSet[t] = true
	}

	if res.FilePath != "" {
		if info, err := os.Stat(res.FilePath); err == nil && info.Mode().IsRegular() && info.Size() <= DefaultMaxPayloadBytes {
			if m := mimeForImageExt(res.FilePath); m != "" {
				add(m)
				if m != "image/png" {
					add("image/png")
				}
			}
		}
	}
	if typeSet["public.png"] || typeSet["public.tiff"] {
		add("image/png")
	}
	if typeSet["public.jpeg"] {
		add("image/jpeg")
	}
	if typeSet["org.webmproject.webp"] {
		add("image/webp")
	}
	if typeSet["com.compuserve.gif"] {
		add("image/gif")
	}
	if typeSet["public.utf8-plain-text"] || typeSet["NSStringPboardType"] {
		add("text/plain;charset=utf-8")
		add("UTF8_STRING")
		add("text/plain")
	}
	return out, nil
}

func isTextMIME(mimeType string) bool {
	base := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	return base == "" || base == "text/plain" || base == "text" || base == "utf8_string" || base == "string"
}

func readRegularFileCapped(path string, maxBytes int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("clipboard path is not a regular file")
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("file size %d exceeds limit %d", info.Size(), maxBytes)
	}
	return os.ReadFile(path)
}

func (c SystemClipboard) ReadMIME(mimeType string) ([]byte, error) {
	if isTextMIME(mimeType) {
		text, err := c.ReadAll()
		if err != nil {
			return nil, err
		}
		return []byte(text), nil
	}

	base := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	const script = `
ObjC.import("AppKit");
function run(argv) {
  const want = argv[0];
  const pb = $.NSPasteboard.generalPasteboard;
  const furl = pb.stringForType("public.file-url");
  const filePath = furl ? ObjC.unwrap($.NSURL.URLWithString(furl).path) : "";
  const direct = {
    "image/png": "public.png",
    "image/jpeg": "public.jpeg",
    "image/webp": "org.webmproject.webp",
    "image/gif": "com.compuserve.gif"
  };
  let data = null;
  if (direct[want]) {
    data = pb.dataForType(direct[want]);
  }
  if ((!data || data.isNil()) && want === "image/png") {
    const tiff = pb.dataForType("public.tiff");
    if (tiff && !tiff.isNil()) {
      const rep = $.NSBitmapImageRep.imageRepWithData(tiff);
      if (rep && !rep.isNil()) {
        data = rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({}));
      }
    }
  }
  if (data && !data.isNil()) {
    return JSON.stringify({ b64: ObjC.unwrap(data.base64EncodedStringWithOptions(0)) });
  }
  if (filePath) {
    return JSON.stringify({ filePath });
  }
  return JSON.stringify({});
}
`
	raw, err := runJXA(script, base)
	if err != nil {
		return nil, fmt.Errorf("read macOS pasteboard image: %w", err)
	}
	var res struct {
		B64      string `json:"b64"`
		FilePath string `json:"filePath"`
	}
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return nil, fmt.Errorf("parse pasteboard image response: %w", err)
	}
	if res.B64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(res.B64)
		if err != nil {
			return nil, fmt.Errorf("decode pasteboard image: %w", err)
		}
		if uint64(len(decoded)) > DefaultMaxPayloadBytes {
			return nil, fmt.Errorf("image size %d exceeds limit %d", len(decoded), DefaultMaxPayloadBytes)
		}
		return decoded, nil
	}
	if res.FilePath != "" && mimeForImageExt(res.FilePath) != "" {
		fileMIME := mimeForImageExt(res.FilePath)
		if fileMIME == base {
			return readRegularFileCapped(res.FilePath, DefaultMaxPayloadBytes)
		}
		if base == "image/png" {
			const convertScript = `
ObjC.import("AppKit");
function run(argv) {
  const raw = $.NSData.dataWithContentsOfFile(argv[0]);
  if (!raw || raw.isNil()) return "";
  const rep = $.NSBitmapImageRep.imageRepWithData(raw);
  if (!rep || rep.isNil()) return "";
  const png = rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({}));
  if (!png || png.isNil()) return "";
  return ObjC.unwrap(png.base64EncodedStringWithOptions(0));
}
`
			b64, err := runJXA(convertScript, res.FilePath)
			if err == nil && b64 != "" {
				return base64.StdEncoding.DecodeString(b64)
			}
		}
	}
	return nil, fmt.Errorf("clipboard does not contain %s", base)
}

func (c SystemClipboard) ReadFile() (string, []byte, error) {
	const script = `
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
const furl = pb.stringForType("public.file-url");
furl ? ObjC.unwrap($.NSURL.URLWithString(furl).path) : "";
`
	filePath, err := runJXA(script)
	if err == nil && filePath != "" {
		data, err := readRegularFileCapped(filePath, DefaultMaxPayloadBytes)
		if err != nil {
			return "", nil, err
		}
		return filepath.Base(filePath), data, nil
	}
	if png, err := c.ReadMIME("image/png"); err == nil && len(png) > 0 {
		return "clipboard.png", png, nil
	}
	return "", nil, errors.New("no file or image on clipboard")
}
