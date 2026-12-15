// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Command ani-web serves a multi-user anime streaming web application.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/aniskip"
	"github.com/Cat-Ling/ani-web/internal/cli"
	"github.com/Cat-Ling/ani-web/internal/config"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
	"github.com/Cat-Ling/ani-web/internal/server"
	"github.com/Cat-Ling/ani-web/web"
)

var version = "0.2.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	opts, err := cli.ParseEnv(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\nTry '%s --help' for more information.\n", cli.ProgramName, err, cli.ProgramName)
		return cli.ExitUsage
	}

	if len(opts.Operands) > 0 {
		fmt.Fprintf(os.Stderr, "%s: unexpected argument: %s\nTry '%s --help' for more information.\n", cli.ProgramName, opts.Operands[0], cli.ProgramName)
		return cli.ExitUsage
	}

	if opts.ShowHelp {
		if err := cli.WriteHelp(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "%s: write help: %v\n", cli.ProgramName, err)
			return cli.ExitError
		}
		return cli.ExitOK
	}

	if opts.ShowVersion {
		if err := cli.WriteVersion(os.Stdout, version); err != nil {
			fmt.Fprintf(os.Stderr, "%s: write version: %v\n", cli.ProgramName, err)
			return cli.ExitError
		}
		return cli.ExitOK
	}

	cfg := config.Load()
	opts.Apply(&cfg)
	cfg.Finalize()

	level := slog.LevelInfo
	if cfg.Quiet {
		level = slog.LevelError
	} else if cfg.Verbose {
		level = slog.LevelDebug
	}

	isTTY := false
	if fi, statErr := os.Stderr.Stat(); statErr == nil {
		isTTY = (fi.Mode() & os.ModeCharDevice) != 0
	}
	useColor := cfg.UseColor(isTTY)

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: level,
	}))
	logger.Debug("startup options applied", "color", useColor)

	miruroClient := miruro.NewClient(cfg.MiruroBase, cfg.ScheduleBase, cfg.CurlBin, nil)
	anilistClient := anilist.NewClient(cfg.AniListURL, nil)
	aniskipClient := aniskip.NewClient("", nil)

	var offlineDB *offlinedb.Store
	if cfg.OfflineDBEnabled {
		offlineDB = offlinedb.NewStore(offlinedb.Config{
			CacheDir:  cfg.CacheDir,
			SourceURL: cfg.OfflineDBURL,
			SeedPaths:      []string{cfg.OfflineDBPath},
			UpdateInterval: cfg.OfflineDBUpdateInterval,
			Logger:         logger,
		})
		if loadErr := offlineDB.LoadLocal(); loadErr == nil {
			st := offlineDB.Status()
			logger.Info("anime-offline-database loaded", "records", st.Records, "last_update", st.LastUpdate)
		} else {
			logger.Debug("no cached anime-offline-database on disk yet; background sync will populate it")
		}
		anilistClient.SetOfflineDB(offlineDB)
	}

	assetsFS := web.Assets()
	if cfg.FrontendDir != "" {
		assetsFS = os.DirFS(cfg.FrontendDir)
		logger.Info("serving frontend directory", "dir", cfg.FrontendDir)
	}
	srv := server.New(cfg, logger, miruroClient, anilistClient, aniskipClient, assetsFS)
	if offlineDB != nil {
		srv.SetOfflineDB(offlineDB)
	}
	defer srv.Close()

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: listen %s: %v\n", cli.ProgramName, cfg.ListenAddr, err)
		return cli.ExitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadTimeout:       30 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	if strings.TrimSpace(os.Getenv("ANI_WEB_MIRURO_BASE")) == "" {
		go func() {
			probeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			if active, err := miruroClient.ResolveActiveDomain(probeCtx); err == nil {
				logger.Info("miruro domain resolved", "base", active)
			} else {
				logger.Warn("miruro domain discovery failed, using fallback", "base", miruroClient.ActiveBase(), "err", err)
			}
		}()
	}
	if offlineDB != nil {
		go offlineDB.StartAutoUpdate(ctx)
	}
	go srv.WarmPublicHome(ctx)

	appURL := config.FormatListenURL(ln.Addr().String())
	if !cfg.Quiet {
		logger.Info("ani-web listening", "url", appURL)
	}

	if cfg.OpenBrowser {
		go openBrowser(appURL)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		srv.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "err", err)
			return cli.ExitError
		}
		return cli.ExitOK
	case err := <-errCh:
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: server error: %v\n", cli.ProgramName, err)
			return cli.ExitError
		}
		return cli.ExitOK
	}
}

func openBrowser(targetURL string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", targetURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
	default:
		cmd = exec.Command("xdg-open", targetURL)
	}
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
	}
}
