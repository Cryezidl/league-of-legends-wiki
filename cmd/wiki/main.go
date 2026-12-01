package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"runeterra-wiki/internal/httpapi"
	"runeterra-wiki/internal/localmedia"
	"runeterra-wiki/internal/postgres"
	"runeterra-wiki/internal/usecase"
	"runeterra-wiki/internal/web"
)

func main() {
	initUsers := flag.Bool("init-users", false, "create the initial editor and moderator accounts")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *initUsers); err != nil {
		slog.Error("wiki command failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, initUsers bool) error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return fmt.Errorf("initialize PostgreSQL pool: %w", err)
	}
	defer pool.Close()

	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	err = pool.Ping(pingCtx)
	cancelPing()
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	store := postgres.New(pool)
	auth := usecase.NewAuth(store)
	if initUsers {
		err := auth.InitAccounts(ctx, os.Getenv("WIKI_EDITOR_PASSWORD"), os.Getenv("WIKI_MODERATOR_PASSWORD"))
		if err == nil {
			slog.Info("initial wiki accounts are ready")
		}
		return err
	}

	secureCookie, err := strconv.ParseBool(envOrDefault("COOKIE_SECURE", "false"))
	if err != nil {
		return errors.New("COOKIE_SECURE must be a boolean")
	}

	images, err := localmedia.NewImages(envOrDefault("MEDIA_DIR", "data/media"))
	if err != nil {
		return err
	}
	defer images.Close()

	mux := http.NewServeMux()
	httpapi.RegisterPublic(mux, usecase.NewPublic(store), images)
	httpapi.RegisterEditorial(mux, usecase.NewEditorial(store), auth, images, secureCookie)
	web.Register(mux)
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	listener, err := net.Listen("tcp", envOrDefault("HTTP_ADDR", "127.0.0.1:8080"))
	if err != nil {
		return err
	}
	defer server.Close()
	slog.Info("wiki server listening", "address", listener.Addr().String())
	serverResult := make(chan error, 1)
	go func() { serverResult <- server.Serve(listener) }()

	select {
	case err := <-serverResult:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
