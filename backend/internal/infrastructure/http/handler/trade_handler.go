package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/dto"
	"github.com/ferdicsantosa/bballtrade/backend/internal/application/usecase/trade"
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

// FindByTarget handles Mode 1a: POST /v1/trades/find-by-target
func (h *TradeHandler) FindByTarget(w http.ResponseWriter, r *http.Request) {
	var req dto.FindByTargetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.uc.FindByTarget(r.Context(), req)
	if err != nil {
		WriteError(w, tradeErrorStatus(err), err.Error())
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
		WriteError(w, tradeErrorStatus(err), err.Error())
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
		WriteError(w, tradeErrorStatus(err), err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
