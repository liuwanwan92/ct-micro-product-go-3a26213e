package authservice

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"go.uber.org/zap"
)

var handlerTestSeq int64

func TestSignupHandler(t *testing.T) {
	log, _ := zap.NewProduction()
	defer log.Sync()
	ctrl := NewSignupController(log)

	t.Run("missing Email header", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/auth/signup", nil)
		req.Header.Set("Username", "u1")
		req.Header.Set("Passwordhash", "h1")
		req.Header.Set("Fullname", "Full Name")
		rr := httptest.NewRecorder()

		ctrl.SignupHandler(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if body := rr.Body.String(); body != "Email Missing" {
			t.Errorf("body: got %q, want %q", body, "Email Missing")
		}
	})

	t.Run("missing Username header", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/auth/signup", nil)
		req.Header.Set("Email", "test@test.com")
		req.Header.Set("Passwordhash", "h1")
		req.Header.Set("Fullname", "Full Name")
		rr := httptest.NewRecorder()

		ctrl.SignupHandler(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if body := rr.Body.String(); body != "Username Missing" {
			t.Errorf("body: got %q, want %q", body, "Username Missing")
		}
	})

	t.Run("missing Passwordhash header", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/auth/signup", nil)
		req.Header.Set("Email", "test@test.com")
		req.Header.Set("Username", "u1")
		req.Header.Set("Fullname", "Full Name")
		rr := httptest.NewRecorder()

		ctrl.SignupHandler(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if body := rr.Body.String(); body != "Passwordhash Missing" {
			t.Errorf("body: got %q, want %q", body, "Passwordhash Missing")
		}
	})

	t.Run("missing Fullname header", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/auth/signup", nil)
		req.Header.Set("Email", "test@test.com")
		req.Header.Set("Username", "u1")
		req.Header.Set("Passwordhash", "h1")
		rr := httptest.NewRecorder()

		ctrl.SignupHandler(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if body := rr.Body.String(); body != "Fullname Missing" {
			t.Errorf("body: got %q, want %q", body, "Fullname Missing")
		}
	})

	t.Run("successful signup", func(t *testing.T) {
		seq := atomic.AddInt64(&handlerTestSeq, 1)
		email := fmt.Sprintf("signup-handler-%d@example.com", seq)
		uname := fmt.Sprintf("signuphandler%d", seq)

		req := httptest.NewRequest("POST", "/auth/signup", nil)
		req.Header.Set("Email", email)
		req.Header.Set("Username", uname)
		req.Header.Set("Passwordhash", "testhash1")
		req.Header.Set("Fullname", "Test User")
		rr := httptest.NewRecorder()

		ctrl.SignupHandler(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("status: got %d, want %d (email=%s, username=%s)", rr.Code, http.StatusOK, email, uname)
		}
		if body := rr.Body.String(); body != "User Created" {
			t.Errorf("body: got %q, want %q", body, "User Created")
		}
	})

	t.Run("duplicate email rejected", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/auth/signup", nil)
		req.Header.Set("Email", "abc@gmail.com")
		req.Header.Set("Username", "unique-handler-dup-test")
		req.Header.Set("Passwordhash", "hash")
		req.Header.Set("Fullname", "Dup Test")
		rr := httptest.NewRecorder()

		ctrl.SignupHandler(rr, req)

		if rr.Code != http.StatusConflict {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusConflict)
		}
		if body := rr.Body.String(); body != "Email or Username already exists" {
			t.Errorf("body: got %q, want %q", body, "Email or Username already exists")
		}
	})
}

func TestSigninHandler(t *testing.T) {
	log, _ := zap.NewProduction()
	defer log.Sync()
	ctrl := NewSigninController(log)

	t.Run("missing Email header", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/signin", nil)
		req.Header.Set("Passwordhash", "hash")
		rr := httptest.NewRecorder()

		ctrl.SigninHandler(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if body := rr.Body.String(); body != "Email Missing" {
			t.Errorf("body: got %q, want %q", body, "Email Missing")
		}
	})

	t.Run("missing Passwordhash header", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/signin", nil)
		req.Header.Set("Email", "abc@gmail.com")
		rr := httptest.NewRecorder()

		ctrl.SigninHandler(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if body := rr.Body.String(); body != "Passwordhash Missing" {
			t.Errorf("body: got %q, want %q", body, "Passwordhash Missing")
		}
	})

	t.Run("non-existent user", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/signin", nil)
		req.Header.Set("Email", "nobody@example.com")
		req.Header.Set("Passwordhash", "hash")
		rr := httptest.NewRecorder()

		ctrl.SigninHandler(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusUnauthorized)
		}
		if body := rr.Body.String(); body != "User Does not Exist" {
			t.Errorf("body: got %q, want %q", body, "User Does not Exist")
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/signin", nil)
		req.Header.Set("Email", "abc@gmail.com")
		req.Header.Set("Passwordhash", "wrongpassword")
		rr := httptest.NewRecorder()

		ctrl.SigninHandler(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusUnauthorized)
		}
		if body := rr.Body.String(); body != "Incorrect Password" {
			t.Errorf("body: got %q, want %q", body, "Incorrect Password")
		}
	})

	t.Run("successful signin returns JWT", func(t *testing.T) {
		t.Setenv("JWT_SECRET", "test-signin-secret")
		req := httptest.NewRequest("GET", "/auth/signin", nil)
		req.Header.Set("Email", "abc@gmail.com")
		req.Header.Set("Passwordhash", "hashedme1")
		rr := httptest.NewRecorder()

		ctrl.SigninHandler(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusOK)
		}
		body := rr.Body.String()
		// JWT tokens have 3 dot-separated parts
		parts := len(splitDot(body))
		if parts != 3 {
			t.Errorf("JWT token format: got %d dot-separated parts, want 3. Body: %q", parts, body)
		}
	})

	t.Run("empty JWT_SECRET returns 500", func(t *testing.T) {
		t.Setenv("JWT_SECRET", "")
		req := httptest.NewRequest("GET", "/auth/signin", nil)
		req.Header.Set("Email", "abc@gmail.com")
		req.Header.Set("Passwordhash", "hashedme1")
		rr := httptest.NewRecorder()

		ctrl.SigninHandler(rr, req)

		if rr.Code != http.StatusInternalServerError {
			t.Errorf("status: got %d, want %d", rr.Code, http.StatusInternalServerError)
		}
	})
}

func splitDot(s string) []string {
	result := []string{}
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}
