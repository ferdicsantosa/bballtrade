package security

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/port"
)

// Excludes easily confused characters (0, O, 1, I, l).
const captchaAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type captchaEntry struct {
	answer    string
	expiresAt time.Time
}

// InMemoryCaptcha generates one-time SVG CAPTCHA challenges stored in memory with TTL.
type InMemoryCaptcha struct {
	mu      sync.Mutex
	entries map[string]captchaEntry
	ttl     time.Duration
}

func NewInMemoryCaptcha(ttl time.Duration) *InMemoryCaptcha {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &InMemoryCaptcha{
		entries: make(map[string]captchaEntry),
		ttl:     ttl,
	}
}

func (c *InMemoryCaptcha) Generate() (*port.CaptchaChallenge, error) {
	code, err := randomString(captchaAlphabet, 5)
	if err != nil {
		return nil, fmt.Errorf("generate captcha code: %w", err)
	}

	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return nil, fmt.Errorf("generate captcha id: %w", err)
	}
	id := hex.EncodeToString(idBytes)
	expiresAt := time.Now().Add(c.ttl)

	svg := renderCaptchaSVG(code)
	encoded := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))

	c.mu.Lock()
	c.cleanupLocked()
	c.entries[id] = captchaEntry{
		answer:    strings.ToUpper(code),
		expiresAt: expiresAt,
	}
	c.mu.Unlock()

	return &port.CaptchaChallenge{
		ID:        id,
		ImageData: encoded,
		ExpiresAt: expiresAt,
	}, nil
}

// Verify checks the answer and immediately consumes the challenge (one-time use).
func (c *InMemoryCaptcha) Verify(id, answer string) bool {
	id = strings.TrimSpace(id)
	answer = strings.ToUpper(strings.TrimSpace(answer))
	if id == "" || answer == "" {
		return false
	}

	c.mu.Lock()
	entry, ok := c.entries[id]
	if ok {
		delete(c.entries, id) // Always consume on attempt to prevent replay/brute-force.
	}
	c.mu.Unlock()

	if !ok || time.Now().After(entry.expiresAt) {
		return false
	}
	return entry.answer == answer
}

func (c *InMemoryCaptcha) cleanupLocked() {
	now := time.Now()
	for k, v := range c.entries {
		if now.After(v.expiresAt) {
			delete(c.entries, k)
		}
	}
}

func randomString(alphabet string, length int) (string, error) {
	var sb strings.Builder
	sb.Grow(length)
	max := big.NewInt(int64(len(alphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(alphabet[n.Int64()])
	}
	return sb.String(), nil
}

func randInt(min, max int) int {
	if max <= min {
		return min
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	if err != nil {
		return min
	}
	return min + int(n.Int64())
}

func renderCaptchaSVG(code string) string {
	var sb strings.Builder
	sb.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="64" viewBox="0 0 200 64">`)
	sb.WriteString(`<rect width="200" height="64" rx="8" fill="#0F172A"/>`)

	// Subtle background interference lines
	lineColors := []string{"#334155", "#475569", "#1E3A8A", "#7C2D12"}
	for i := 0; i < 6; i++ {
		x1 := randInt(0, 40)
		y1 := randInt(5, 59)
		x2 := randInt(160, 200)
		y2 := randInt(5, 59)
		color := lineColors[i%len(lineColors)]
		sb.WriteString(fmt.Sprintf(`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="1.5" opacity="0.65"/>`, x1, y1, x2, y2, color))
	}

	// Render each character with slight rotation and vertical jitter
	textColors := []string{"#F8FAFC", "#38BDF8", "#FBBF24", "#34D399", "#F472B6"}
	for i, ch := range code {
		x := 22 + i*34 + randInt(-3, 3)
		y := 42 + randInt(-6, 6)
		rot := randInt(-18, 18)
		color := textColors[i%len(textColors)]
		sb.WriteString(fmt.Sprintf(
			`<text x="%d" y="%d" fill="%s" font-family="monospace, sans-serif" font-size="30" font-weight="bold" transform="rotate(%d %d %d)">%c</text>`,
			x, y, color, rot, x, y, ch,
		))
	}

	// Noise dots
	for i := 0; i < 18; i++ {
		cx := randInt(8, 192)
		cy := randInt(8, 56)
		sb.WriteString(fmt.Sprintf(`<circle cx="%d" cy="%d" r="1.3" fill="#64748B" opacity="0.55"/>`, cx, cy))
	}

	sb.WriteString(`</svg>`)
	return sb.String()
}
