package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shadowshot-x/micro-product-go/authservice/jwt"
	"go.uber.org/zap"
)

const testSecret = "test-middleware-secret"

func makeValidToken(t *testing.T) string {
	t.Helper()
	claims := jwt.ClaimsMap{
		Aud: "test.example.com",
		Iss: "example.com",
		Exp: fmt.Sprint(time.Now().Add(time.Hour).Unix()),
	}
	token, err := jwt.GenerateToken("HS256", claims, testSecret)
	if err != nil {
		t.Fatalf("failed to generate test token: %v", err)
	}
	return token
}

func makeExpiredToken(t *testing.T) string {
	t.Helper()
	claims := jwt.ClaimsMap{
		Aud: "test.example.com",
		Iss: "example.com",
		Exp: fmt.Sprint(time.Now().Add(-time.Minute).Unix()),
	}
	token, err := jwt.GenerateToken("HS256", claims, testSecret)
	if err != nil {
		t.Fatalf("failed to generate test token: %v", err)
	}
	return token
}

func nextHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
		rw.Write([]byte("reached protected handler"))
	})
}

func TestTokenValidationMiddleware(t *testing.T) {
	log, _ := zap.NewProduction()
	defer log.Sync()
	tm := NewTokenMiddleware(log)

	t.Run("missing token header", func(t *testing.T) {
		t.Setenv("JWT_SECRET", testSecret)
		req := httptest.NewRequest("GET", "/claims/upload", nil)
		rr := httptest.NewRecorder()
		tm.TokenValidationMiddleware(nextHandler()).ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("status code: got %d, want %d", rr.Code, http.StatusUnauthorized)
		}
		if body := rr.Body.String(); body != "Token Missing" {
			t.Errorf("body: got %q, want %q", body, "Token Missing")
		}
	})

	t.Run("empty JWT_SECRET returns 500", func(t *testing.T) {
		t.Setenv("JWT_SECRET", "")
		req := httptest.NewRequest("GET", "/claims/upload", nil)
		req.Header.Set("Token", "some.token.value")
		rr := httptest.NewRecorder()
		tm.TokenValidationMiddleware(nextHandler()).ServeHTTP(rr, req)

		if rr.Code != http.StatusInternalServerError {
			t.Errorf("status code: got %d, want %d", rr.Code, http.StatusInternalServerError)
		}
	})

	t.Run("corrupt token", func(t *testing.T) {
		t.Setenv("JWT_SECRET", testSecret)
		req := httptest.NewRequest("GET", "/claims/upload", nil)
		req.Header.Set("Token", "corrupttoken")
		rr := httptest.NewRecorder()
		tm.TokenValidationMiddleware(nextHandler()).ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("status code: got %d, want %d", rr.Code, http.StatusUnauthorized)
		}
		if body := rr.Body.String(); body != jwt.CORRUPT_TOKEN {
			t.Errorf("body: got %q, want %q", body, jwt.CORRUPT_TOKEN)
		}
	})

	t.Run("expired token", func(t *testing.T) {
		t.Setenv("JWT_SECRET", testSecret)
		token := makeExpiredToken(t)
		req := httptest.NewRequest("GET", "/claims/upload", nil)
		req.Header.Set("Token", token)
		rr := httptest.NewRecorder()
		tm.TokenValidationMiddleware(nextHandler()).ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("status code: got %d, want %d", rr.Code, http.StatusUnauthorized)
		}
		if body := rr.Body.String(); body != jwt.EXPIRED_TOKEN {
			t.Errorf("body: got %q, want %q", body, jwt.EXPIRED_TOKEN)
		}
	})

	t.Run("valid token passes through", func(t *testing.T) {
		t.Setenv("JWT_SECRET", testSecret)
		token := makeValidToken(t)
		req := httptest.NewRequest("GET", "/claims/upload", nil)
		req.Header.Set("Token", token)
		rr := httptest.NewRecorder()
		tm.TokenValidationMiddleware(nextHandler()).ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("status code: got %d, want %d (middleware should pass through to next handler)", rr.Code, http.StatusOK)
		}
		if body := rr.Body.String(); body != "reached protected handler" {
			t.Errorf("body: got %q, want %q (next handler was not called)", body, "reached protected handler")
		}
	})

	t.Run("invalid token (wrong secret)", func(t *testing.T) {
		t.Setenv("JWT_SECRET", "different-secret-than-token-was-signed-with")
		token := makeValidToken(t)
		req := httptest.NewRequest("GET", "/claims/upload", nil)
		req.Header.Set("Token", token)
		rr := httptest.NewRecorder()
		tm.TokenValidationMiddleware(nextHandler()).ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("status code: got %d, want %d", rr.Code, http.StatusUnauthorized)
		}
	})
}
