package security

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	turnstileVerifyURL     = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	turnstileAlwaysPassKey = "1x0000000000000000000000000000000AA"
)

type TurnstileClient struct {
	secretKey  string
	httpClient *http.Client
}

func NewTurnstileClient(secretKey string) *TurnstileClient {
	return &TurnstileClient{
		secretKey: strings.TrimSpace(secretKey),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

type turnstileResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

func (t *TurnstileClient) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, nil
	}

	// In local dev using Cloudflare's official always-pass test secret key,
	// allow offline/local testing without requiring outbound access to Cloudflare.
	if t.secretKey == turnstileAlwaysPassKey {
		return true, nil
	}

	form := url.Values{}
	form.Set("secret", t.secretKey)
	form.Set("response", token)
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, turnstileVerifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return false, fmt.Errorf("create turnstile request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := t.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("turnstile verify request: %w", err)
	}
	defer resp.Body.Close()

	var parsed turnstileResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return false, fmt.Errorf("decode turnstile response: %w", err)
	}

	if !parsed.Success {
		slog.Warn("turnstile verification rejected", "error_codes", parsed.ErrorCodes, "remote_ip", remoteIP)
	}

	return parsed.Success, nil
}
