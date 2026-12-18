// JURUS-lite API: reads settings, connects to Postgres, starts the server.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/afham-abqary/jurus-lite/api/internal/api"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	// Docker runs "jurus -healthcheck" because the image has no curl or shell.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		c := http.Client{Timeout: 2 * time.Second}
		res, err := c.Get("http://127.0.0.1:8080/health")
		if err != nil || res.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	auth := api.NewCloudflareAuth(ctx, os.Getenv("ACCESS_TEAM"), strings.Split(os.Getenv("ACCESS_AUDS"), ","))
	perMin, err := strconv.Atoi(env("RATE_LIMIT_PER_MIN", "60"))
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              env("LISTEN", ":8080"),
		Handler:           api.New(&api.Store{DB: db}, auth, log, perMin).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("started", "addr", srv.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done(): // SIGTERM: finish open requests, then exit
		end, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(end)
	}
}

// connect uses DATABASE_URL on your laptop. On Azure it uses the VM's key card, so there is no password.
func connect(ctx context.Context) (*pgxpool.Pool, error) {
	if url := os.Getenv("DATABASE_URL"); url != "" {
		return pgxpool.New(ctx, url)
	}
	cfg, err := pgxpool.ParseConfig("host=" + os.Getenv("DB_HOST") + " port=5432 dbname=" + os.Getenv("DB_NAME") +
		" user=" + os.Getenv("DB_USER") + " sslmode=verify-full connect_timeout=5")
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	cred, err := azidentity.NewManagedIdentityCredential(&azidentity.ManagedIdentityCredentialOptions{
		ID: azidentity.ClientID(os.Getenv("AZURE_CLIENT_ID")),
	})
	if err != nil {
		return nil, err
	}
	// Runs before every new connection. The SDK caches the token until it is close to expiry.
	cfg.BeforeConnect = func(ctx context.Context, c *pgx.ConnConfig) error {
		tok, err := cred.GetToken(ctx, policy.TokenRequestOptions{
			Scopes: []string{"https://ossrdbms-aad.database.windows.net/.default"},
		})
		if err != nil {
			return err
		}
		c.Password = tok.Token
		return nil
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
