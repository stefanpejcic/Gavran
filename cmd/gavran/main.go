// SPDX-License-Identifier: GPL-3.0-or-later

// Command gavran runs the Gavran database web client.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
	"github.com/stefanpejcic/gavran/internal/httpapi"
	"github.com/stefanpejcic/gavran/internal/tlsx"
	"github.com/stefanpejcic/gavran/internal/ui"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-version" || os.Args[1] == "--version") {
		fmt.Println(version)
		return
	}
	if len(os.Args) > 1 && (os.Args[1] == "-check" || os.Args[1] == "--check") {
		if err := check(os.Getenv, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gavran:", err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "gavran:", err)
		os.Exit(1)
	}
}

// check validates the configuration without serving, for installers that change it.
func check(getenv func(string) string, out io.Writer) error {
	cfg, err := config.Load(getenv, config.SystemLookup)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	if _, err := tlsx.RootCAs(cfg.TLSCA); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "configuration ok")
	return err
}

func run(ctx context.Context, getenv func(string) string, logOut io.Writer) error {
	cfg, err := config.Load(getenv, config.SystemLookup)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{Level: level})))

	codec, err := auth.NewCodec(cfg.SecretKey)
	if err != nil {
		return err
	}
	roots, err := tlsx.RootCAs(cfg.TLSCA)
	if err != nil {
		return err
	}
	connector := &dbx.Connector{
		TLS:          cfg.DBTLS,
		RootCAs:      roots,
		Guard:        cfg.DBMode == config.ModeAny,
		AllowPrivate: cfg.DBAllowPrivate,
	}
	pool := dbx.NewPool(10 * time.Minute)
	go pool.Run()
	defer pool.Close()

	opts := httpapi.Options{
		Version:       version,
		Static:        ui.FS(),
		HTTPS:         cfg.HTTPS(),
		Codec:         codec,
		Opener:        connector,
		Pool:          pool,
		Mode:          cfg.DBMode,
		Servers:       cfg.DBHosts,
		Engine:        cfg.DBEngine,
		SSOEnabled:    cfg.SSOEnabled(),
		SSOMode:       cfg.SSOMode,
		Sockets:       cfg.DBSockets,
		SessionTTL:    cfg.SessionTTL,
		EmbedSecret:   cfg.EmbedSecret,
		EmbedFrom:     cfg.EmbedFrom,
		QueryTimeout:  cfg.QueryTimeout,
		MaxRows:       cfg.MaxRows,
		ImportMaxSize: cfg.ImportMaxSize,
		TrustProxy:    cfg.TrustProxy,
		Brand:         cfg.Brand,
	}
	if cfg.SSOEnabled() && cfg.SSOMode == config.SSOCredentials {
		opts.SSO = auth.NewSSOVerifier(cfg.SSOSecret)
	} else if cfg.SSOEnabled() {
		srv := cfg.DBHosts[0]
		target := dbx.Target{Host: srv.Host, Port: srv.Port, Engine: srv.Engine}
		adminKey := dbx.Key(srv.Name, cfg.SSOAdminUser, cfg.SSOAdminPassword)
		temp := &auth.TempUsers{
			Grants:   cfg.SSOGrants,
			Postgres: srv.Engine == config.EnginePostgres,
			Admin: func(ctx context.Context) (*sql.DB, error) {
				return pool.Get(ctx, adminKey, func(ctx context.Context) (*sql.DB, error) {
					return connector.Open(ctx, target, cfg.SSOAdminUser, cfg.SSOAdminPassword)
				})
			},
		}
		opts.SSO = auth.NewSSOVerifier(cfg.SSOSecret)
		opts.TempUsers = temp
		go sweepTempUsers(ctx, temp)
	}
	handler := httpapi.New(opts)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	if cfg.HTTPS() {
		reloader, err := tlsx.NewReloader(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			return err
		}
		srv.TLSConfig = tlsx.ServerConfig(reloader)
		go reloadOnHUP(ctx, reloader)
	}

	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Listen, "https", cfg.HTTPS(), "mode", cfg.DBMode, "version", version)
		if cfg.HTTPS() {
			errc <- srv.ListenAndServeTLS("", "")
		} else {
			errc <- srv.ListenAndServe()
		}
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// sweepTempUsers drops expired temporary users on startup and every few minutes; replicas may all do it.
func sweepTempUsers(ctx context.Context, temp *auth.TempUsers) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		sctx, cancel := context.WithTimeout(ctx, time.Minute)
		n, err := temp.Sweep(sctx, time.Now())
		cancel()
		if err != nil {
			slog.Warn("temporary user sweep failed", "err", err)
		} else if n > 0 {
			slog.Info("temporary users swept", "dropped", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func reloadOnHUP(ctx context.Context, r *tlsx.Reloader) {
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)
	for {
		select {
		case <-ctx.Done():
			return
		case <-hup:
			if err := r.Reload(); err != nil {
				slog.Error("tls reload failed, keeping current certificate", "err", err)
			} else {
				slog.Info("tls certificate reloaded on SIGHUP")
			}
		}
	}
}
