package handler

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/port"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/security"
)

type SecurityHandler struct {
	captcha           port.CaptchaManager
	turnstile         port.TurnstileVerifier
	cookies           port.SessionCookieManager
	turnstileSiteKey  string
	trustProxyHeaders bool
	vipPasscode       string
}

func NewSecurityHandler(
	captcha port.CaptchaManager,
	turnstile port.TurnstileVerifier,
	cookies port.SessionCookieManager,
	turnstileSiteKey string,
	trustProxyHeaders bool,
	vipPasscode string,
) *SecurityHandler {
	return &SecurityHandler{
		captcha:           captcha,
		turnstile:         turnstile,
		cookies:           cookies,
		turnstileSiteKey:  turnstileSiteKey,
		trustProxyHeaders: trustProxyHeaders,
		vipPasscode:       strings.TrimSpace(vipPasscode),
	}
}

// GetCaptcha issues a new one-time SVG CAPTCHA challenge.
func (h *SecurityHandler) GetCaptcha(w http.ResponseWriter, r *http.Request) {
	challenge, err := h.captcha.Generate()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to generate captcha")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"captcha_id":         challenge.ID,
		"image_data":         challenge.ImageData,
		"expires_at":         challenge.ExpiresAt,
		"turnstile_site_key": h.turnstileSiteKey,
	})
}

type verifyHumanRequest struct {
	TurnstileToken string `json:"turnstile_token"`
	CaptchaID      string `json:"captcha_id"`
	CaptchaAnswer  string `json:"captcha_answer"`
	Website        string `json:"website"`      // Honeypot field — must stay empty for real humans.
	VIPPasscode    string `json:"vip_passcode"` // Optional owner/demo pass to bypass daily AI quota.
}

// VerifyHuman checks Honeypot + Cloudflare Turnstile + SVG CAPTCHA, then issues an HttpOnly signed cookie.
func (h *SecurityHandler) VerifyHuman(w http.ResponseWriter, r *http.Request) {
	var req verifyHumanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Layer 3: Honeypot check
	if strings.TrimSpace(req.Website) != "" {
		WriteError(w, http.StatusForbidden, "bot activity detected")
		return
	}

	// Layer 2: One-time SVG CAPTCHA check
	if !h.captcha.Verify(req.CaptchaID, req.CaptchaAnswer) {
		WriteError(w, http.StatusForbidden, "incorrect or expired CAPTCHA answer — please try a new code")
		return
	}

	// Layer 1: Cloudflare Turnstile server-side verification
	remoteIP := security.ExtractClientIP(r, h.trustProxyHeaders)
	ok, err := h.turnstile.Verify(r.Context(), req.TurnstileToken, remoteIP)
	if err != nil {
		WriteError(w, http.StatusBadGateway, "failed to verify Turnstile challenge")
		return
	}
	if !ok {
		WriteError(w, http.StatusForbidden, "Cloudflare Turnstile verification failed")
		return
	}

	// Optional VIP Pass check (disabled when VIP_PASSCODE env is empty)
	isVIP := false
	providedPass := strings.TrimSpace(req.VIPPasscode)
	if providedPass != "" {
		if h.vipPasscode == "" || subtle.ConstantTimeCompare([]byte(providedPass), []byte(h.vipPasscode)) != 1 {
			WriteError(w, http.StatusForbidden, "invalid VIP passcode")
			return
		}
		isVIP = true
	}

	expiresAt := h.cookies.Issue(w, remoteIP, isVIP)
	WriteJSON(w, http.StatusOK, map[string]any{
		"verified":   true,
		"vip":        isVIP,
		"expires_at": expiresAt,
	})
}

// GetStatus reports whether the current browser holds a valid signed verification cookie.
func (h *SecurityHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	verified, isVIP, expiresAt := h.cookies.Verify(r)
	resp := map[string]any{
		"verified":           verified,
		"vip":                isVIP,
		"turnstile_site_key": h.turnstileSiteKey,
	}
	if verified {
		resp["expires_at"] = expiresAt
	}
	WriteJSON(w, http.StatusOK, resp)
}

// RequireVerifiedHuman blocks requests without a valid signed verification cookie.
func (h *SecurityHandler) RequireVerifiedHuman(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, _, _ := h.cookies.Verify(r); !ok {
			WriteError(w, http.StatusForbidden, "human verification required — please complete the Turnstile and CAPTCHA check")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// IsVIPRequest returns true if the request carries a valid signed VIP cookie.
func (h *SecurityHandler) IsVIPRequest(r *http.Request) bool {
	ok, isVIP, _ := h.cookies.Verify(r)
	return ok && isVIP
}
