package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/port"
)

const perAttemptTimeout = 25 * time.Second

// Client communicates with any OpenAI-compatible /chat/completions API (including Google Gemini /v1beta/openai).
// Includes bounded per-attempt timeout, retry on transient 503/429 spikes, and fast failover to fallbackModel.
type Client struct {
	baseURL       string
	apiKey        string
	fallbackModel string
	httpClient    *http.Client
}

func NewClient(baseURL, apiKey, fallbackModel string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &Client{
		baseURL:       strings.TrimSuffix(strings.TrimSpace(baseURL), "/"),
		apiKey:        strings.TrimSpace(apiKey),
		fallbackModel: strings.TrimSpace(fallbackModel),
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) Chat(ctx context.Context, req port.ChatRequest) (*port.ChatResponse, error) {
	if c.apiKey == "" || c.apiKey == "your-gemini-api-key-here" {
		return nil, fmt.Errorf("LLM_API_KEY is not configured")
	}

	resp, status, err := c.chatWithRetries(ctx, req, 1)
	if err == nil {
		return resp, nil
	}

	isTimeout := errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout")

	// If primary model timed out or returned transient 503/429 and a different fallback model
	// is configured, immediately fail over to the faster fallback model.
	if (isTransientStatus(status) || isTimeout) && c.fallbackModel != "" && c.fallbackModel != req.Model {
		slog.Warn("primary LLM model slow or unavailable, failing over", "primary", req.Model, "fallback", c.fallbackModel, "status", status, "error", err)
		fallbackReq := req
		fallbackReq.Model = c.fallbackModel
		fbResp, fbStatus, fbErr := c.chatWithRetries(ctx, fallbackReq, 1)
		if fbErr == nil {
			return fbResp, nil
		}
		if isTransientStatus(fbStatus) || errors.Is(fbErr, context.DeadlineExceeded) {
			return nil, fmt.Errorf("Gemini AI timed out or is experiencing high demand — please retry in a few seconds")
		}
		return nil, fbErr
	}

	if isTransientStatus(status) || isTimeout {
		return nil, fmt.Errorf("Gemini AI timed out or is experiencing high demand — please retry in a few seconds")
	}
	return nil, err
}

func (c *Client) chatWithRetries(ctx context.Context, req port.ChatRequest, maxRetries int) (*port.ChatResponse, int, error) {
	var lastErr error
	var lastStatus int

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 1000 * time.Millisecond
			select {
			case <-ctx.Done():
				return nil, 0, ctx.Err()
			case <-time.After(backoff):
			}
		}

		resp, status, err := c.doChatOnce(ctx, req)
		if err == nil {
			return resp, status, nil
		}
		lastErr = err
		lastStatus = status

		// Do not retry a 25s timeout on the same hung model; let failover handle it quickly.
		if !isTransientStatus(status) {
			break
		}
	}
	return nil, lastStatus, lastErr
}

func (c *Client) doChatOnce(ctx context.Context, req port.ChatRequest) (*port.ChatResponse, int, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, perAttemptTimeout)
	defer cancel()

	body, err := json.Marshal(req)
	if err != nil {
		return nil, 0, fmt.Errorf("marshal chat request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(attemptCtx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("create http request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, 0, fmt.Errorf("execute llm request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, resp.StatusCode, fmt.Errorf("llm api error (status %d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var chatResp port.ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("decode llm response: %w", err)
	}
	if len(chatResp.Choices) == 0 {
		return nil, resp.StatusCode, fmt.Errorf("llm returned empty choices")
	}

	return &chatResp, resp.StatusCode, nil
}

func isTransientStatus(status int) bool {
	return status == http.StatusServiceUnavailable ||
		status == http.StatusBadGateway ||
		status == http.StatusGatewayTimeout ||
		status == http.StatusTooManyRequests
}
