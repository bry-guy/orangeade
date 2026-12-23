package cmd

import (
	"reflect"
	"testing"
)

func TestParseAliasInvocation(t *testing.T) {
	cases := []struct {
		name   string
		argv0  string
		args   []string
		want   aliasDispatch
		wantOK bool
	}{
		{
			name:   "xdg-open",
			argv0:  "/home/brain/.local/bin/xdg-open",
			args:   []string{"https://example.com/auth"},
			want:   aliasDispatch{action: "open", args: []string{"https://example.com/auth"}},
			wantOK: true,
		},
		{
			name:   "pbcopy with socket flag",
			argv0:  "pbcopy",
			args:   []string{"--socket", "/tmp/custom.sock", "hello"},
			want:   aliasDispatch{action: "copy", args: []string{"hello"}, socket: "/tmp/custom.sock"},
			wantOK: true,
		},
		{
			name:   "pbpaste",
			argv0:  "/usr/local/bin/pbpaste",
			args:   nil,
			want:   aliasDispatch{action: "paste", args: []string{}},
			wantOK: true,
		},
		{
			name:   "xclip copy",
			argv0:  "xclip",
			args:   []string{"-selection", "clipboard", "-i"},
			want:   aliasDispatch{action: "copy", args: nil},
			wantOK: true,
		},
		{
			name:   "xclip paste",
			argv0:  "xclip",
			args:   []string{"-o", "-selection", "clipboard"},
			want:   aliasDispatch{action: "paste", args: nil},
			wantOK: true,
		},
		{
			name:   "wl-copy",
			argv0:  "wl-copy",
			args:   []string{"abc"},
			want:   aliasDispatch{action: "copy", args: []string{"abc"}},
			wantOK: true,
		},
		{
			name:   "orangeade normal CLI",
			argv0:  "orangeade",
			args:   []string{"copy", "hello"},
			want:   aliasDispatch{},
			wantOK: false,
		},
		{
			name:   "lemonade normal subcommands",
			argv0:  "lemonade",
			args:   []string{"open", "https://example.com"},
			want:   aliasDispatch{},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseAliasInvocation(tc.argv0, tc.args)
			if ok != tc.wantOK {
				t.Fatalf("ok=%v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got.action != tc.want.action || got.socket != tc.want.socket || !reflect.DeepEqual(got.args, tc.want.args) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
