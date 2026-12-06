package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"study-tracker/internal/admin"
	"study-tracker/internal/auth"
	"study-tracker/internal/config"
	"study-tracker/internal/dashboard"
	"study-tracker/internal/db"
	"study-tracker/internal/health"
	"study-tracker/internal/httpx"
	"study-tracker/internal/mailer"
	"study-tracker/internal/ratelimit"
	"study-tracker/internal/student"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load(envFile())
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	if err := pool.Ping(pingCtx); err != nil {
		log.Printf("warning: database not reachable at startup: %v", err)
	}
	cancel()

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           NewRouter(cfg, pool),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Go API listening on %s (dev mode: %v)", server.Addr, cfg.DevMode)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Print("shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelShutdown()
	return server.Shutdown(shutdownCtx)
}

func NewRouter(cfg config.Config, pool *pgxpool.Pool) http.Handler {
	var (
		m              mailer.Mailer
		requestLimiter ratelimit.Limiter
		verifyLimiter  ratelimit.Limiter
	)
	if cfg.ResendAPIKey != "" {
		m = mailer.NewResend(cfg.ResendAPIKey, cfg.EmailFrom)
	} else {
		m = mailer.DevLog{}
	}
	if cfg.UpstashURL != "" && cfg.UpstashToken != "" {
		requestLimiter = ratelimit.NewUpstash(cfg.UpstashURL, cfg.UpstashToken, "go:ratelimit:otp-request", auth.RequestLimit, auth.RequestWindow)
		verifyLimiter = ratelimit.NewUpstash(cfg.UpstashURL, cfg.UpstashToken, "go:ratelimit:otp-verify", auth.VerifyLimit, auth.VerifyWindow)
	} else {
		requestLimiter = ratelimit.NewMemory(auth.RequestLimit, auth.RequestWindow)
		verifyLimiter = ratelimit.NewMemory(auth.VerifyLimit, auth.VerifyWindow)
	}

	protected := http.NewServeMux()
	auth.NewHandler(auth.NewService(pool, m, requestLimiter, verifyLimiter)).Register(protected)
	admin.NewHandler(admin.NewService(pool)).Register(protected)
	student.NewHandler(student.NewService(pool)).Register(protected)
	dashboard.NewHandler(pool).Register(protected)

	root := http.NewServeMux()
	health.NewHandler(pool).Register(root)
	root.Handle("/", httpx.RequireInternalToken(cfg.InternalToken, protected))

	return httpx.Recover(httpx.LogRequests(root))
}

func envFile() string {
	if v, ok := os.LookupEnv("GO_ENV_FILE"); ok {
		return v
	}
	return ".env"
}
