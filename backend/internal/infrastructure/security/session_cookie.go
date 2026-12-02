package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const VerifiedCookieName = "bball_verified"

// CookieManager issues and verifies HMAC-SHA256 signed HttpOnly cookies for verified humans.
type CookieManager struct {
	secret   []byte
	secure   bool
	sameSite http.SameSite
	ttl      time.Duration
}

func NewCookieManager(secret string, secure bool, sameSiteStr string, ttl time.Duration) *CookieManager {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	sameSite := http.SameSiteLaxMode
	switch strings.ToLower(strings.TrimSpace(sameSiteStr)) {
	case "none":
		sameSite = http.SameSiteNoneMode
	case "strict":
		sameSite = http.SameSiteStrictMode
	}
	return &CookieManager{
		secret:   []byte(secret),
		secure:   secure,
		sameSite: sameSite,
		ttl:      ttl,
	}
}

func (m *CookieManager) Issue(w http.ResponseWriter, remoteIP string) time.Time {
	expiresAt := time.Now().Add(m.ttl)
	expUnix := strconv.FormatInt(expiresAt.Unix(), 10)
	sig := m.sign(expUnix)
	value := fmt.Sprintf("%s.%s", expUnix, sig)

	http.SetCookie(w, &http.Cookie{
		Name:     VerifiedCookieName,
		Value:    value,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(m.ttl.Seconds()),
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: m.sameSite,
	})
	return expiresAt
}

func (m *CookieManager) Verify(r *http.Request) (bool, time.Time) {
	cookie, err := r.Cookie(VerifiedCookieName)
	if err != nil || cookie == nil {
		return false, time.Time{}
	}

	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return false, time.Time{}
	}

	expUnixStr, providedSig := parts[0], parts[1]
	expectedSig := m.sign(expUnixStr)
	if !hmac.Equal([]byte(providedSig), []byte(expectedSig)) {
		return false, time.Time{}
	}

	expUnix, err := strconv.ParseInt(expUnixStr, 10, 64)
	if err != nil {
		return false, time.Time{}
	}
	expiresAt := time.Unix(expUnix, 0)
	if time.Now().After(expiresAt) {
		return false, time.Time{}
	}

	return true, expiresAt
}

func (m *CookieManager) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     VerifiedCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: m.sameSite,
	})
}

func (m *CookieManager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}
