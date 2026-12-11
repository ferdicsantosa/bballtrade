package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/dto"
	"github.com/ferdicsantosa/bballtrade/backend/internal/application/usecase/trade"
	chimw "github.com/go-chi/chi/v5/middleware"
)

type TradeHandler struct {
	uc *trade.UseCase
}

func NewTradeHandler(uc *trade.UseCase) *TradeHandler {
	return &TradeHandler{uc: uc}
}

func tradeErrorStatus(err error) int {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "timed out") || strings.Contains(msg, "deadline exceeded") {
		return http.StatusGatewayTimeout
	}
	if strings.Contains(msg, "llm ") || strings.Contains(msg, "gemini") || strings.Contains(msg, "high demand") {
		return http.StatusBadGateway
	}
	return http.StatusBadRequest
}

func writeTradeError(w http.ResponseWriter, r *http.Request, err error) {
	status := tradeErrorStatus(err)
	attrs := []any{
		"request_id", chimw.GetReqID(r.Context()),
		"path", r.URL.Path,
		"status", status,
		"error", err.Error(),
	}
	if status >= 500 {
		slog.Error("trade request failed", attrs...)
	} else {
		slog.Warn("trade request rejected", attrs...)
	}
	WriteError(w, status, err.Error())
}

// FindByTarget handles Mode 1a: POST /v1/trades/find-by-target
func (h *TradeHandler) FindByTarget(w http.ResponseWriter, r *http.Request) {
	var req dto.FindByTargetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.uc.FindByTarget(r.Context(), req)
	if err != nil {
		writeTradeError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// FindByOffer handles Mode 1b: POST /v1/trades/find-by-offer
func (h *TradeHandler) FindByOffer(w http.ResponseWriter, r *http.Request) {
	var req dto.FindByOfferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.uc.FindByOffer(r.Context(), req)
	if err != nil {
		writeTradeError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// EvaluateTrade handles Mode 2: POST /v1/trades/evaluate
func (h *TradeHandler) EvaluateTrade(w http.ResponseWriter, r *http.Request) {
	var req dto.EvaluateTradeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.uc.EvaluateTrade(r.Context(), req)
	if err != nil {
		writeTradeError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
