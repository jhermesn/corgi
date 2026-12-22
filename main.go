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
	verifier, err := newVerifier(requiredEnv("AUTH_ISSUER"), requiredEnv("AUTH_AUDIENCE"), os.Getenv("AUTH_JWKS_URL"))
	if err != nil {
		exit("finding the signing keys of AUTH_ISSUER (set AUTH_JWKS_URL if it has no OIDC discovery)", err)
	}
	return requireToken(verifier, os.Getenv("AUTH_HEADER"))
}

// newVerifier finds the signing keys through OIDC discovery unless jwksURL is set.
func newVerifier(issuer, audience, jwksURL string) (*oidc.IDTokenVerifier, error) {
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: timeout})
	config := &oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256}}
	if jwksURL != "" {
		return oidc.NewVerifier(issuer, oidc.NewRemoteKeySet(ctx, jwksURL), config), nil
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, err
	}
	return provider.VerifierContext(ctx, config), nil
}

func requiredEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		exit("reading the configuration", errors.New(name+" is required, see https://github.com/jhermesn/corgi#settings"))
	}
	return value
}

func exit(action string, err error) {
	slog.Error(action, "error", err)
	os.Exit(1)
}
