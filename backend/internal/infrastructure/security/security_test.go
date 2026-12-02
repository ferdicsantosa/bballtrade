package security

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestInMemoryCaptcha_GenerateVerifyAndOneTimeUse(t *testing.T) {
	c := NewInMemoryCaptcha(2 * time.Minute)
	ch, err := c.Generate()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(ch.ImageData, "data:image/svg+xml;base64,") {
		t.Fatalf("expected base64 svg image data, got %s", ch.ImageData)
	}

	// Peek stored answer for unit testing
	c.mu.Lock()
	answer := c.entries[ch.ID].answer
	c.mu.Unlock()

	// Wrong answer consumes the challenge
	if c.Verify(ch.ID, "WRONG") {
		t.Fatalf("expected wrong answer to fail")
	}
	// Replay with correct answer after failed attempt must also fail (one-time use)
	if c.Verify(ch.ID, answer) {
		t.Fatalf("expected challenge to be consumed after first attempt")
	}

	// Fresh challenge with lowercase answer should pass
	ch2, _ := c.Generate()
	c.mu.Lock()
	ans2 := c.entries[ch2.ID].answer
	c.mu.Unlock()

	if !c.Verify(ch2.ID, strings.ToLower(ans2)) {
		t.Fatalf("expected case-insensitive verification to pass")
	}
	// Replay of valid challenge must fail
	if c.Verify(ch2.ID, ans2) {
		t.Fatalf("expected replay to fail")
	}
}

func TestCookieManager_IssueAndVerify(t *testing.T) {
	mgr := NewCookieManager("super-secret-key", false, "Lax", 10*time.Minute)

	rec := httptest.NewRecorder()
	mgr.Issue(rec, "127.0.0.1", true)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != VerifiedCookieName {
		t.Fatalf("expected %s cookie, got %+v", VerifiedCookieName, cookies)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/security/status", nil)
	req.AddCookie(cookies[0])

	ok, isVIP, exp := mgr.Verify(req)
	if !ok || !isVIP || exp.Before(time.Now()) {
		t.Fatalf("expected valid VIP cookie, got ok=%v vip=%v exp=%v", ok, isVIP, exp)
	}

	// Tampered cookie must be rejected
	tampered := *cookies[0]
	tampered.Value = tampered.Value + "a"
	reqBad := httptest.NewRequest(http.MethodGet, "/v1/security/status", nil)
	reqBad.AddCookie(&tampered)
	if ok, _, _ := mgr.Verify(reqBad); ok {
		t.Fatalf("expected tampered cookie to fail verification")
	}
}

func TestIPRateLimiter(t *testing.T) {
	rl := NewIPRateLimiter(2, time.Minute, false)

	if !rl.Allow("10.0.0.1") {
		t.Fatal("1st request should be allowed")
	}
	if !rl.Allow("10.0.0.1") {
		t.Fatal("2nd request should be allowed")
	}
	if rl.Allow("10.0.0.1") {
		t.Fatal("3rd request should be blocked")
	}
	// Different IP should still be allowed
	if !rl.Allow("10.0.0.2") {
		t.Fatal("different IP should be allowed")
	}
}
