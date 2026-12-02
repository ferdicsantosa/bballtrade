package port

import (
	"context"
	"net/http"
	"time"
)

type CaptchaChallenge struct {
	ID        string    `json:"captcha_id"`
	ImageData string    `json:"image_data"` // data:image/svg+xml;base64,...
	ExpiresAt time.Time `json:"expires_at"`
}

type CaptchaManager interface {
	Generate() (*CaptchaChallenge, error)
	Verify(id, answer string) bool
}

type TurnstileVerifier interface {
	Verify(ctx context.Context, token, remoteIP string) (bool, error)
}

type SessionCookieManager interface {
	Issue(w http.ResponseWriter, remoteIP string, isVIP bool) time.Time
	Verify(r *http.Request) (verified bool, isVIP bool, expiresAt time.Time)
	Clear(w http.ResponseWriter)
}
