// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package cli_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Cat-Ling/ani-web/internal/cli"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		args      []string
		posixOnly bool
		want      cli.Options
		wantErr   bool
	}{
		{
			name: "short clustered flags and listen value",
			args: []string{"-qv", "-l:9090", "-m", "dub", "-Q", "720p"},
			want: cli.Options{
				Quiet:      true,
				Verbose:    true,
				ListenAddr: ":9090",
				Mode:       "dub",
				Quality:    "720p",
				Operands:   []string{},
			},
		},
		{
			name: "long options with equals and separator",
			args: []string{"--listen=127.0.0.1:4000", "--no-open", "--color=never", "--", "--help"},
			want: cli.Options{
				ListenAddr: "127.0.0.1:4000",
				NoOpen:     true,
				ColorMode:  "never",
				Operands:   []string{"--help"},
			},
		},
		{
			name:      "posixly correct stops at first operand",
			args:      []string{"operand", "-v"},
			posixOnly: true,
			want: cli.Options{
				Operands: []string{"operand", "-v"},
			},
		},
		{
			name:    "invalid mode rejected",
			args:    []string{"--mode=raw"},
			wantErr: true,
		},
		{
			name:    "unknown flag rejected",
			args:    []string{"--does-not-exist"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := cli.Parse(tc.args, tc.posixOnly)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if !errors.Is(err, cli.ErrUsage) {
					t.Fatalf("expected ErrUsage, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.ListenAddr != tc.want.ListenAddr ||
				got.Mode != tc.want.Mode ||
				got.Quality != tc.want.Quality ||
				got.Quiet != tc.want.Quiet ||
				got.Verbose != tc.want.Verbose ||
				got.NoOpen != tc.want.NoOpen ||
				got.ColorMode != tc.want.ColorMode ||
				len(got.Operands) != len(tc.want.Operands) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestWriteVersion(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := cli.WriteVersion(&buf, "0.2.0"); err != nil {
		t.Fatalf("WriteVersion: %v", err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "ani-web 0.2.0\n") {
		t.Fatalf("unexpected first line: %q", out)
	}
	if !strings.Contains(out, "License GPLv3+") {
		t.Fatalf("missing GPLv3+ line: %q", out)
	}
}
