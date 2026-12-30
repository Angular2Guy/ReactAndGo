package token

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-jwt-secret"

func runCheckToken(header string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if header != "" {
		req.Header.Set(HeaderAuth, header)
	}
	c.Request = req
	CheckToken(c)
	return c, w
}

func signClaims(t *testing.T, secret string, claims jwt.MapClaims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return signed
}

func validClaims() jwt.MapClaims {
	return jwt.MapClaims{
		TokenSub:      "alice",
		TokenUuid:     "12345678-1234-1234-1234-123456789012",
		TokenAuth:     "GUEST,USER",
		TokenLastMsg:  time.Now().Add(-time.Second).Unix(),
		TokenExp:      time.Now().Add(time.Minute).Unix(),
		TokenIssuer:   TokenIssValue,
		TokenAudience: TokenAudValue,
	}
}

func TestCheckTokenValidToken(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	t.Setenv("MSG_MESSAGES", "")
	LoggedOutUsers = nil

	created, err := CreateToken(TokenUser{Username: "alice", Roles: []string{"USER"}})
	if err != nil {
		t.Fatalf("CreateToken failed: %v", err)
	}
	c, w := runCheckToken(HeaderBearer + " " + created)
	if c.IsAborted() {
		t.Fatalf("expected token to be accepted, status: %d", w.Code)
	}
	if got := c.GetString("user"); got != "alice" {
		t.Fatalf("expected user alice, got %q", got)
	}
	if got := c.GetString("uuid"); len(got) < 10 {
		t.Fatalf("expected uuid claim to be set, got %q", got)
	}
	roles := c.GetString("roles")
	if !strings.Contains(roles, string(GuestRole)) || !strings.Contains(roles, string(UserRole)) {
		t.Fatalf("expected guest and user roles, got %q", roles)
	}
}

func TestCheckTokenRejectsInvalidHeaders(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	LoggedOutUsers = nil

	created, err := CreateToken(TokenUser{Username: "alice"})
	if err != nil {
		t.Fatalf("CreateToken failed: %v", err)
	}
	cases := map[string]string{
		"empty":          "",
		"missing token":  HeaderBearer,
		"short token":    HeaderBearer + " abc",
		"invalid token":  HeaderBearer + " not-a-valid-token",
		"wrong scheme":   "Basic " + created,
		"too many parts": HeaderBearer + " " + created + " extra",
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			c, w := runCheckToken(header)
			if !c.IsAborted() || w.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 for header %q, got aborted=%v status=%d", header, c.IsAborted(), w.Code)
			}
		})
	}
}

func TestCheckTokenRejectsWrongSecret(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	LoggedOutUsers = nil

	wrongToken := signClaims(t, "another-secret", validClaims())
	c, w := runCheckToken(HeaderBearer + " " + wrongToken)
	if !c.IsAborted() || w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong secret, got aborted=%v status=%d", c.IsAborted(), w.Code)
	}
}

func TestCheckTokenRejectsNonHS512Algorithms(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	LoggedOutUsers = nil

	for name, method := range map[string]*jwt.SigningMethodHMAC{
		"HS256": jwt.SigningMethodHS256,
		"HS384": jwt.SigningMethodHS384,
	} {
		t.Run(name, func(t *testing.T) {
			signed, err := jwt.NewWithClaims(method, validClaims()).SignedString([]byte(testSecret))
			if err != nil {
				t.Fatalf("failed to sign token: %v", err)
			}
			c, w := runCheckToken(HeaderBearer + " " + signed)
			if !c.IsAborted() || w.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 for %s token, got aborted=%v status=%d", name, c.IsAborted(), w.Code)
			}
		})
	}
}

func TestCheckTokenRejectsInvalidIssuerAndAudience(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	LoggedOutUsers = nil

	cases := map[string]func(jwt.MapClaims){
		"wrong issuer":     func(c jwt.MapClaims) { c[TokenIssuer] = "someone-else" },
		"wrong audience":   func(c jwt.MapClaims) { c[TokenAudience] = "someone-else" },
		"missing issuer":   func(c jwt.MapClaims) { delete(c, TokenIssuer) },
		"missing audience": func(c jwt.MapClaims) { delete(c, TokenAudience) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			claims := validClaims()
			mutate(claims)
			tokenStr := signClaims(t, testSecret, claims)
			c, w := runCheckToken(HeaderBearer + " " + tokenStr)
			if !c.IsAborted() || w.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got aborted=%v status=%d", c.IsAborted(), w.Code)
			}
		})
	}
}

func TestCheckTokenRejectsExpiredAndFutureTokens(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	LoggedOutUsers = nil

	expiredClaims := validClaims()
	expiredClaims[TokenExp] = time.Now().Add(-time.Minute).Unix()
	expiredToken := signClaims(t, testSecret, expiredClaims)

	futureClaims := validClaims()
	futureClaims[TokenLastMsg] = time.Now().Add(time.Minute).Unix()
	futureToken := signClaims(t, testSecret, futureClaims)

	for name, tokenStr := range map[string]string{"expired": expiredToken, "future": futureToken} {
		t.Run(name, func(t *testing.T) {
			c, w := runCheckToken(HeaderBearer + " " + tokenStr)
			if !c.IsAborted() || w.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 for %s token, got aborted=%v status=%d", name, c.IsAborted(), w.Code)
			}
		})
	}
}

func TestCheckTokenRejectsMalformedClaimsWithoutPanic(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	LoggedOutUsers = nil

	cases := map[string]jwt.MapClaims{
		"missing uuid": {
			TokenSub:     "alice",
			TokenAuth:    "GUEST,USER",
			TokenLastMsg: time.Now().Add(-time.Second).Unix(),
			TokenExp:     time.Now().Add(time.Minute).Unix(),
		},
		"wrong claim type": {
			TokenSub:     "alice",
			TokenUuid:    42,
			TokenAuth:    "GUEST,USER",
			TokenLastMsg: time.Now().Add(-time.Second).Unix(),
			TokenExp:     time.Now().Add(time.Minute).Unix(),
		},
		"missing exp": {
			TokenSub:     "alice",
			TokenUuid:    "12345678-1234-1234-1234-123456789012",
			TokenAuth:    "GUEST,USER",
			TokenLastMsg: time.Now().Add(-time.Second).Unix(),
		},
	}
	for name, claims := range cases {
		t.Run(name, func(t *testing.T) {
			tokenStr := signClaims(t, testSecret, claims)
			c, w := runCheckToken(HeaderBearer + " " + tokenStr)
			if !c.IsAborted() || w.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got aborted=%v status=%d", c.IsAborted(), w.Code)
			}
		})
	}
}

func TestCheckTokenRejectsLoggedOutUser(t *testing.T) {
	t.Setenv(JwtTokenSecret, testSecret)
	t.Setenv("MSG_MESSAGES", "")
	LoggedOutUsers = nil
	t.Cleanup(func() { LoggedOutUsers = nil })

	tokenStr := signClaims(t, testSecret, validClaims())
	LoggedOutUsers = []LoggedOutUserOut{{
		Username:   "alice",
		Uuid:       "12345678-1234-1234-1234-123456789012",
		LastLogout: time.Now(),
	}}
	c, w := runCheckToken(HeaderBearer + " " + tokenStr)
	if !c.IsAborted() || w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for logged out user, got aborted=%v status=%d", c.IsAborted(), w.Code)
	}
}
