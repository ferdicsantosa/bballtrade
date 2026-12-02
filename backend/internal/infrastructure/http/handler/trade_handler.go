package handler

import (
	"encoding/json"
	"net/http"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/dto"
	"github.com/ferdicsantosa/bballtrade/backend/internal/application/usecase/trade"
)

type TradeHandler struct {
	uc *trade.UseCase
}

func NewTradeHandler(uc *trade.UseCase) *TradeHandler {
	return &TradeHandler{uc: uc}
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
		WriteError(w, http.StatusBadRequest, err.Error())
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
		WriteError(w, http.StatusBadRequest, err.Error())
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
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
