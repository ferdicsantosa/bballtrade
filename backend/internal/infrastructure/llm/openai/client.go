package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/port"
)

// Client communicates with any OpenAI-compatible /chat/completions API (including Google Gemini /v1beta/openai).
// Includes automatic retry with backoff on transient 503/502/504 spikes and optional fallback model routing.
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

	resp, status, err := c.chatWithRetries(ctx, req, 2)
	if err == nil {
		return resp, nil
	}

	// If primary model is experiencing temporary high demand (503/502/504/429) and a different fallback model
	// is configured, automatically fail over to the fallback model.
	if isTransientStatus(status) && c.fallbackModel != "" && c.fallbackModel != req.Model {
		slog.Warn("primary LLM model unavailable, falling back", "primary", req.Model, "fallback", c.fallbackModel, "status", status)
		fallbackReq := req
		fallbackReq.Model = c.fallbackModel
		fbResp, fbStatus, fbErr := c.chatWithRetries(ctx, fallbackReq, 1)
		if fbErr == nil {
			return fbResp, nil
		}
		if isTransientStatus(fbStatus) {
			return nil, fmt.Errorf("Gemini AI is temporarily experiencing high demand — please retry in a few seconds")
		}
		return nil, fbErr
	}

	if isTransientStatus(status) {
		return nil, fmt.Errorf("Gemini AI is temporarily experiencing high demand — please retry in a few seconds")
	}
	return nil, err
}

func (c *Client) chatWithRetries(ctx context.Context, req port.ChatRequest, maxRetries int) (*port.ChatResponse, int, error) {
	var lastErr error
	var lastStatus int

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 1200 * time.Millisecond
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

		if !isTransientStatus(status) {
			break
		}
	}
	return nil, lastStatus, lastErr
}

func (c *Client) doChatOnce(ctx context.Context, req port.ChatRequest) (*port.ChatResponse, int, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, 0, fmt.Errorf("marshal chat request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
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
