package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGetAuthenticatedUsername(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("missing user claim aborts with unauthorized", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		username, ok := getAuthenticatedUsername(c)
		if ok || username != "" {
			t.Fatalf("expected no username, got %q ok=%v", username, ok)
		}
		if !c.IsAborted() || w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got aborted=%v status=%d", c.IsAborted(), w.Code)
		}
	})

	t.Run("returns username from token context", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user", "alice")
		username, ok := getAuthenticatedUsername(c)
		if !ok || username != "alice" {
			t.Fatalf("expected alice, got %q ok=%v", username, ok)
		}
		if c.IsAborted() {
			t.Fatal("expected request not to be aborted")
		}
	})
}

func TestIsAuthorizedUserUuid(t *testing.T) {
	cases := []struct {
		name          string
		requested     string
		authenticated string
		want          bool
	}{
		{"matching uuid", "user-uuid-1234", "user-uuid-1234", true},
		{"mismatching uuid", "other-uuid-1234", "user-uuid-1234", false},
		{"empty requested uuid", "", "user-uuid-1234", false},
		{"empty authenticated uuid", "user-uuid-1234", "", false},
		{"both empty", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isAuthorizedUserUuid(tc.requested, tc.authenticated); got != tc.want {
				t.Fatalf("isAuthorizedUserUuid(%q, %q) = %v, want %v", tc.requested, tc.authenticated, got, tc.want)
			}
		})
	}
}

func TestGetAuthenticatedUserUuidRequiresAuthenticatedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	userUuid, ok := getAuthenticatedUserUuid(c)
	if ok || userUuid != "" {
		t.Fatalf("expected no user uuid, got %q ok=%v", userUuid, ok)
	}
	if !c.IsAborted() || w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got aborted=%v status=%d", c.IsAborted(), w.Code)
	}
}
