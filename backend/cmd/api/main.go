package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/usecase/roster"
	"github.com/ferdicsantosa/bballtrade/backend/internal/application/usecase/trade"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/service"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/config"
	infrahttp "github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/http"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/http/handler"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/llm/openai"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/persistence/postgres"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/security"
)

func main() {
	config.LoadEnv()

	cfg := config.Load()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case slog.LevelKey:
				a.Key = "severity"
				if lvl, ok := a.Value.Any().(slog.Level); ok && lvl == slog.LevelWarn {
					a.Value = slog.StringValue("WARNING")
				}
			case slog.MessageKey:
				a.Key = "message"
			}
			return a
		},
	}))
	slog.SetDefault(logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Database
	db, err := postgres.NewConnection(ctx, cfg.Database)
	if err != nil {
		slog.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if cfg.Database.AutoMigrate {
		if err := postgres.RunMigrations(ctx, db); err != nil {
			slog.Error("failed to run migrations", "error", err)
			os.Exit(1)
		}
		slog.Info("database migrations applied")
	}

	// Domain Services
	salaryCapSvc := service.NewSalaryCapService(
		cfg.SalaryCap.SalaryCapUSD,
		cfg.SalaryCap.LuxuryTaxUSD,
		cfg.SalaryCap.FirstApronUSD,
		cfg.SalaryCap.SecondApronUSD,
	)

	// Repositories
	teamRepo := postgres.NewTeamRepository(db)
	playerRepo := postgres.NewPlayerRepository(db)
	historyRepo := postgres.NewHistoricalTradeRepository(db)

	// LLM Provider (Google Gemini via OpenAI-compatible /chat/completions with retry & fallback)
	llmClient := openai.NewClient(cfg.LLM.BaseURL, cfg.LLM.APIKey, cfg.LLM.FallbackModel, cfg.LLM.Timeout)

	// Anti-Bot Security Components
	captchaMgr := security.NewInMemoryCaptcha(5 * time.Minute)
	turnstileVerifier := security.NewTurnstileClient(cfg.Security.TurnstileSecretKey)
	cookieMgr := security.NewCookieManager(
		cfg.Security.CookieHMACSecret,
		cfg.Security.CookieSecure,
		cfg.Security.CookieSameSite,
		cfg.Security.CookieTTL,
	)
	readLimiter := security.NewIPRateLimiter(cfg.RateLimit.ReadPerMinute, time.Minute, cfg.Security.TrustProxyHeaders)
	aiLimiter := security.NewIPRateLimiter(cfg.RateLimit.AIPerDay, 24*time.Hour, cfg.Security.TrustProxyHeaders)

	// Use Cases
	rosterUC := roster.NewUseCase(teamRepo, playerRepo, salaryCapSvc)
	tradeUC := trade.NewUseCase(teamRepo, playerRepo, historyRepo, salaryCapSvc, llmClient, cfg.LLM.DefaultModel)

	// HTTP Handlers & Router
	securityHandler := handler.NewSecurityHandler(
		captchaMgr,
		turnstileVerifier,
		cookieMgr,
		cfg.Security.TurnstileSiteKey,
		cfg.Security.TrustProxyHeaders,
		cfg.Security.VIPPasscode,
	)
	rosterHandler := handler.NewRosterHandler(rosterUC)
	tradeHandler := handler.NewTradeHandler(tradeUC)

	router := infrahttp.NewRouter(infrahttp.RouterDeps{
		AllowedOrigins:  cfg.Server.CORSAllowedOrigins,
		PingDB:          db.Ping,
		ReadRateLimiter: readLimiter,
		AIRateLimiter:   aiLimiter,
		SecurityHandler: securityHandler,
		RosterHandler:   rosterHandler,
		TradeHandler:    tradeHandler,
	})

	srv := &http.Server{
		Addr:         cfg.Server.Addr(),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	go func() {
		slog.Info("starting bballtrade API server", "addr", cfg.Server.Addr(), "model", cfg.LLM.DefaultModel)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down server")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
	time.Sleep(100 * time.Millisecond)
}
