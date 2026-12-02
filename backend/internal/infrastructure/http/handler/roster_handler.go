package handler

import (
	"net/http"
	"strconv"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/usecase/roster"
	"github.com/go-chi/chi/v5"
)

type RosterHandler struct {
	uc *roster.UseCase
}

func NewRosterHandler(uc *roster.UseCase) *RosterHandler {
	return &RosterHandler{uc: uc}
}

// ListTeams returns all 30 NBA teams with computed payrolls and salary cap warnings.
func (h *RosterHandler) ListTeams(w http.ResponseWriter, r *http.Request) {
	resp, err := h.uc.ListTeams(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to load teams")
		return
	}
	WriteJSON(w, http.StatusOK, resp)
}

// ListTeamPlayers returns the roster for a specific team ID.
func (h *RosterHandler) ListTeamPlayers(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	teamID, err := strconv.Atoi(idStr)
	if err != nil || teamID <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid team id")
		return
	}

	players, err := h.uc.ListTeamPlayers(r.Context(), teamID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to load team players")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"team_id": teamID,
		"players": players,
	})
}

// SearchPlayers searches players across the league by name and optional team_id.
func (h *RosterHandler) SearchPlayers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("search")
	var teamID *int
	if tidStr := r.URL.Query().Get("team_id"); tidStr != "" {
		tid, err := strconv.Atoi(tidStr)
		if err != nil || tid <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid team_id query param")
			return
		}
		teamID = &tid
	}

	limit := 50
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	players, err := h.uc.SearchPlayers(r.Context(), q, teamID, limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to search players")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"players": players,
	})
}
