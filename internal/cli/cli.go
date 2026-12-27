// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package cli implements POSIX/GNU getopt_long-style option parsing,
// usage formatting, and version reporting for ani-web.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Cat-Ling/ani-web/internal/config"
)

const (
	// ProgramName is the canonical command name used in --version and diagnostics.
	ProgramName = "ani-web"

	// ExitOK indicates successful execution.
	ExitOK = 0

	// ExitError indicates an operational or runtime failure.
	ExitError = 1

	// ExitUsage indicates invalid command-line syntax.
	ExitUsage = 2
)

// ErrUsage wraps CLI syntax and option validation errors.
var ErrUsage = errors.New("usage error")

// Options holds parsed command-line options.
type Options struct {
	ShowHelp    bool
	ShowVersion bool
	ListenAddr  string
	Mode        string
	Quality     string
	FrontendDir string
	AllowNSFW   bool
	Open        bool
	NoOpen      bool
	Quiet         bool
	Verbose       bool
	LastVerbosity string
	ColorMode     string
	Operands      []string
}

// Parse parses argv (os.Args[1:]) following POSIX.1 and GNU getopt_long rules.
func Parse(args []string, posixOnly bool) (Options, error) {
	opts := Options{
		Operands: []string{},
	}

	stopOptions := false
	for i := 0; i < len(args); i++ {
		arg := args[i]

		if stopOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			opts.Operands = append(opts.Operands, arg)
			if posixOnly {
				stopOptions = true
			}
			continue
		}

		if arg == "--" {
			stopOptions = true
			continue
		}

		if strings.HasPrefix(arg, "--") {
			consumed, err := parseLong(&opts, arg[2:], args[i+1:])
			if err != nil {
				return Options{}, err
			}
			i += consumed
			continue
		}

		consumed, err := parseShort(&opts, arg[1:], args[i+1:])
		if err != nil {
			return Options{}, err
		}
		i += consumed
	}

	return opts, nil
}

// ParseEnv checks POSIXLY_CORRECT and parses args accordingly.
func ParseEnv(args []string) (Options, error) {
	posixOnly := os.Getenv("POSIXLY_CORRECT") != ""
	return Parse(args, posixOnly)
}

// Apply merges explicit CLI options onto a loaded Config.
func (o Options) Apply(cfg *config.Config) {
	if o.ListenAddr != "" {
		cfg.ListenAddr = o.ListenAddr
	}
	if o.Mode != "" {
		cfg.Mode = o.Mode
	}
	if o.Quality != "" {
		cfg.Quality = o.Quality
	}
	if o.FrontendDir != "" {
		cfg.FrontendDir = filepath.Clean(o.FrontendDir)
	}
	if o.AllowNSFW {
		cfg.AllowNSFW = true
	}
	if o.Open {
		cfg.OpenBrowser = true
	}
	if o.NoOpen {
		cfg.OpenBrowser = false
	}
	switch o.LastVerbosity {
	case "quiet":
		cfg.Quiet = true
		cfg.Verbose = false
	case "verbose":
		cfg.Quiet = false
		cfg.Verbose = true
	default:
		if o.Quiet {
			cfg.Quiet = true
		}
		if o.Verbose {
			cfg.Verbose = true
		}
	}
	if o.ColorMode != "" {
		cfg.ColorMode = o.ColorMode
	}
}

// WriteHelp writes plain GNU-style usage output to w.
func WriteHelp(w io.Writer) error {
	_, err := fmt.Fprintf(w, `Usage: %s [OPTION]...
Run a local anime streaming web interface backed by ani-cli sources.

  -l, --listen=ADDR      HTTP listen address (default: %s)
  -m, --mode=MODE        audio track preference: sub, dub (default: %s)
  -Q, --quality=QUAL     stream quality: best, worst, 1080p, 720p (default: %s)
      --frontend-dir=DIR serve an optional external frontend directory instead of the built-in UI
      --nsfw             include adult (18+) titles in search, browse, and schedule
      --open             launch a browser automatically on startup
      --no-open          do not launch a browser automatically on startup (default)
  -q, --quiet            suppress non-error log messages
  -v, --verbose          enable debug log messages
      --color=WHEN       colorize log output: auto, always, never (default: auto)
      --no-color         disable colored log output
  -h, --help             display this help and exit
  -V, --version          output version information and exit

Report bugs to: https://github.com/Cat-Ling/ani-web/issues
Home page: https://github.com/Cat-Ling/ani-web
`, ProgramName, config.DefaultListenAddr, config.DefaultMode, config.DefaultQuality)
	return err
}

// WriteVersion writes GNU Coding Standards version and license output to w.
func WriteVersion(w io.Writer, version string) error {
	if version == "" {
		version = "0.4.2"
	}
	_, err := fmt.Fprintf(w, `%s %s
Copyright (C) 2026 ani-web contributors
License GPLv3+: GNU GPL version 3 or later <https://gnu.org/licenses/gpl.html>
This is free software: you are free to change and redistribute it.
There is NO WARRANTY, to the extent permitted by law.
`, ProgramName, version)
	return err
}

func parseLong(opts *Options, token string, rest []string) (int, error) {
	name, val, hasVal := strings.Cut(token, "=")
	consumed := 0

	needVal := func() (string, error) {
		if hasVal {
			return val, nil
		}
		if len(rest) == 0 {
			return "", fmt.Errorf("%w: option '--%s' requires an argument", ErrUsage, name)
		}
		consumed = 1
		return rest[0], nil
	}

	rejectVal := func() error {
		if hasVal {
			return fmt.Errorf("%w: option '--%s' does not take an argument", ErrUsage, name)
		}
		return nil
	}

	switch name {
	case "help":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.ShowHelp = true
	case "version":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.ShowVersion = true
	case "listen":
		v, err := needVal()
		if err != nil {
			return 0, err
		}
		opts.ListenAddr = v
	case "mode":
		v, err := needVal()
		if err != nil {
			return 0, err
		}
		if v != "sub" && v != "dub" {
			return 0, fmt.Errorf("%w: invalid mode %q (expected sub or dub)", ErrUsage, v)
		}
		opts.Mode = v
	case "quality":
		v, err := needVal()
		if err != nil {
			return 0, err
		}
		qNorm, ok := validateQuality(v)
		if !ok {
			return 0, fmt.Errorf("%w: invalid quality %q (expected best, worst, 1080p, 720p, 480p, or 360p)", ErrUsage, v)
		}
		opts.Quality = qNorm
	case "frontend-dir":
		v, err := needVal()
		if err != nil {
			return 0, err
		}
		opts.FrontendDir = v
	case "nsfw":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.AllowNSFW = true
	case "open":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.Open = true
		opts.NoOpen = false
	case "no-open":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.NoOpen = true
		opts.Open = false
	case "quiet":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.Quiet = true
		opts.LastVerbosity = "quiet"
	case "verbose":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.Verbose = true
		opts.LastVerbosity = "verbose"
	case "no-color":
		if err := rejectVal(); err != nil {
			return 0, err
		}
		opts.ColorMode = "never"
	case "color":
		v, err := needVal()
		if err != nil {
			return 0, err
		}
		if v != "auto" && v != "always" && v != "never" {
			return 0, fmt.Errorf("%w: invalid color setting %q (expected auto, always, or never)", ErrUsage, v)
		}
		opts.ColorMode = v
	default:
		return 0, fmt.Errorf("%w: unrecognized option '--%s'", ErrUsage, name)
	}

	return consumed, nil
}

func parseShort(opts *Options, cluster string, rest []string) (int, error) {
	for i := 0; i < len(cluster); i++ {
		ch := cluster[i]
		takeVal := func() (string, int, error) {
			if i+1 < len(cluster) {
				return cluster[i+1:], 0, nil
			}
			if len(rest) == 0 {
				return "", 0, fmt.Errorf("%w: option '-%c' requires an argument", ErrUsage, ch)
			}
			return rest[0], 1, nil
		}

		switch ch {
		case 'h':
			opts.ShowHelp = true
		case 'V':
			opts.ShowVersion = true
		case 'q':
			opts.Quiet = true
			opts.LastVerbosity = "quiet"
		case 'v':
			opts.Verbose = true
			opts.LastVerbosity = "verbose"
		case 'l':
			v, consumed, err := takeVal()
			if err != nil {
				return 0, err
			}
			opts.ListenAddr = v
			return consumed, nil
		case 'm':
			v, consumed, err := takeVal()
			if err != nil {
				return 0, err
			}
			if v != "sub" && v != "dub" {
				return 0, fmt.Errorf("%w: invalid mode %q (expected sub or dub)", ErrUsage, v)
			}
			opts.Mode = v
			return consumed, nil
		case 'Q':
			v, consumed, err := takeVal()
			if err != nil {
				return 0, err
			}
			qNorm, ok := validateQuality(v)
			if !ok {
				return 0, fmt.Errorf("%w: invalid quality %q (expected best, worst, 1080p, 720p, 480p, or 360p)", ErrUsage, v)
			}
			opts.Quality = qNorm
			return consumed, nil
		default:
			return 0, fmt.Errorf("%w: invalid option -- '%c'", ErrUsage, ch)
		}
	}

	return 0, nil
}

func validateQuality(raw string) (string, bool) {
	q := strings.ToLower(strings.TrimSpace(raw))
	switch q {
	case "best", "worst", "360", "480", "720", "1080", "360p", "480p", "720p", "1080p":
		return q, true
	default:
		return "", false
	}
}
