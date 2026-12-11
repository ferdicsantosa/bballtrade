package http

import (
	"context"
	"net/http"

	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/http/handler"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/http/middleware"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/security"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

type RouterDeps struct {
	AllowedOrigins  []string
	PingDB          func(ctx context.Context) error
	ReadRateLimiter *security.IPRateLimiter
	AIRateLimiter   *security.IPRateLimiter
	SecurityHandler *handler.SecurityHandler
	RosterHandler   *handler.RosterHandler
	TradeHandler    *handler.TradeHandler
}

func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(middleware.RequestLogger)
	r.Use(chimw.Recoverer)
	r.Use(middleware.CORS(deps.AllowedOrigins))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		handler.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		if deps.PingDB != nil {
			if err := deps.PingDB(r.Context()); err != nil {
				handler.WriteError(w, http.StatusServiceUnavailable, "database not ready")
				return
			}
		}
		handler.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	r.Route("/v1", func(r chi.Router) {
		// Anti-Bot Security Gate
		r.Route("/security", func(r chi.Router) {
			r.Get("/status", deps.SecurityHandler.GetStatus)
			r.Group(func(r chi.Router) {
				if deps.ReadRateLimiter != nil {
					r.Use(deps.ReadRateLimiter.Middleware)
				}
				r.Get("/captcha", deps.SecurityHandler.GetCaptcha)
				r.Post("/verify", deps.SecurityHandler.VerifyHuman)
			})
		})

		// Read-only roster endpoints (no public write endpoints by design).
		r.Group(func(r chi.Router) {
			if deps.ReadRateLimiter != nil {
				r.Use(deps.ReadRateLimiter.Middleware)
			}
			r.Get("/teams", deps.RosterHandler.ListTeams)
			r.Get("/teams/{id}/players", deps.RosterHandler.ListTeamPlayers)
			r.Get("/players", deps.RosterHandler.SearchPlayers)
		})

		// Protected AI Trade Simulation endpoints (Verified Cookie + 10/day IP Limit, bypassed for VIP pass)
		r.Route("/trades", func(r chi.Router) {
			r.Use(deps.SecurityHandler.RequireVerifiedHuman)
			if deps.AIRateLimiter != nil {
				r.Use(deps.AIRateLimiter.MiddlewareWithSkip(deps.SecurityHandler.IsVIPRequest))
			}

			r.Post("/find-by-target", deps.TradeHandler.FindByTarget)
			r.Post("/find-by-offer", deps.TradeHandler.FindByOffer)
			r.Post("/evaluate", deps.TradeHandler.EvaluateTrade)
		})
	})

	return r
}
