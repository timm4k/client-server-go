package auth

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "unit-test-only-signing-key-32-bytes-long"

func TestTokenValidation(t *testing.T) {
	valid, err := Issue(testSecret, 42, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := Parse(testSecret, valid)
	if err != nil || claims.UserID != 42 {
		t.Fatalf("Unexpected claims: %v, %v", claims, err)
	}
	for _, tc := range []struct {
		name        string
		userID      uint
		expiry      time.Time
		tokenIssuer string
		method      jwt.SigningMethod
	}{
		{"expired", 42, time.Now().Add(-time.Hour), issuer, jwt.SigningMethodHS256},
		{"wrong issuer", 42, time.Now().Add(time.Hour), "other-service", jwt.SigningMethodHS256},
		{"wrong algorithm", 42, time.Now().Add(time.Hour), issuer, jwt.SigningMethodHS384},
		{"zero identity", 0, time.Now().Add(time.Hour), issuer, jwt.SigningMethodHS256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := jwt.NewWithClaims(tc.method, Claims{UserID: tc.userID, RegisteredClaims: jwt.RegisteredClaims{Issuer: tc.tokenIssuer, Subject: strconv.FormatUint(uint64(tc.userID), 10), ExpiresAt: jwt.NewNumericDate(tc.expiry)}}).SignedString([]byte(testSecret))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = Parse(testSecret, raw); err == nil {
				t.Fatal("Invalid token was accepted")
			}
		})
	}
	t.Run("missing expiration", func(t *testing.T) {
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{UserID: 42, RegisteredClaims: jwt.RegisteredClaims{Issuer: issuer, Subject: "42"}}).SignedString([]byte(testSecret))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Parse(testSecret, raw); err == nil {
			t.Fatal("Token without expiration was accepted")
		}
	})
	if _, err = Parse("different-signing-key", valid); err == nil {
		t.Fatal("Wrong signature was accepted")
	}
	if _, err = Parse(testSecret, valid+"modified"); err == nil {
		t.Fatal("Modified token was accepted")
	}
}

func TestAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	token, err := Issue(testSecret, 7, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/private", AuthMiddleware(testSecret), func(c *gin.Context) {
		identity, ok := c.Get("userID")
		if !ok || identity != uint(7) {
			t.Error("Middleware did not pass user identity")
		}
		c.Status(http.StatusNoContent)
	})
	for _, header := range []string{"", "Bearer", "Basic " + token, "Bearer invalid", "Bearer " + token} {
		req := httptest.NewRequest(http.MethodGet, "/private", nil)
		req.Header.Set("Authorization", header)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		want := http.StatusUnauthorized
		if header == "Bearer "+token {
			want = http.StatusNoContent
		}
		if response.Code != want {
			t.Fatalf("Header %q: got %d, want %d", header, response.Code, want)
		}
	}
}
