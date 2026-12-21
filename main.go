// Corgi is a URL shortener with short legs: one owner, one binary, one file.
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const timeout = 10 * time.Second

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	baseURL := strings.TrimSuffix(requiredEnv("BASE_URL"), "/")
	authenticate := authentication()
	links, err := openStore(cmp.Or(os.Getenv("DATA_FILE"), "/data/links.json"))
	if err != nil {
		exit("opening links", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	public := serve(cmp.Or(os.Getenv("PORT"), "8080"), publicHandler(links))
	admin := serve(cmp.Or(os.Getenv("ADMIN_PORT"), "8081"), adminHandler(links, baseURL, authenticate))
	<-ctx.Done()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := errors.Join(public.Shutdown(ctx), admin.Shutdown(ctx)); err != nil {
		slog.Error("shutting down", "error", err)
	}
}

func serve(port string, handler http.Handler) *http.Server {
	server := &http.Server{Addr: ":" + port, Handler: handler, ReadTimeout: timeout, WriteTimeout: timeout}
	go func() {
		slog.Info("listening", "port", port)
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			exit("listening", err)
		}
	}()
	return server
}

func authentication() func(http.Handler) http.Handler {
	if os.Getenv("AUTH") == "off" {
		slog.Warn("AUTH=off: anyone who reaches the admin port can manage links")
		return func(next http.Handler) http.Handler { return next }
	}
	keys := oidc.NewRemoteKeySet(context.Background(), requiredEnv("AUTH_JWKS_URL"))
	verifier := oidc.NewVerifier(requiredEnv("AUTH_ISSUER"), keys, &oidc.Config{
		ClientID:             requiredEnv("AUTH_AUDIENCE"),
		SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256},
	})
	return requireToken(verifier, cmp.Or(os.Getenv("AUTH_HEADER"), "Authorization"))
}

func requiredEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		exit("reading configuration", errors.New(name+" is required"))
	}
	return value
}

func exit(action string, err error) {
	slog.Error(action, "error", err)
	os.Exit(1)
}
