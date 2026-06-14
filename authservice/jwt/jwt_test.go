package jwt

import (
	"fmt"
	"testing"
	"time"
)

const testSecret = "test-jwt-secret-for-unit-tests"

func TestGenerateToken(t *testing.T) {
	t.Parallel()

	claims := ClaimsMap{
		Aud: "test.example.com",
		Iss: "example.com",
		Exp: fmt.Sprint(time.Now().Add(time.Hour).Unix()),
	}
	token, err := GenerateToken("HS256", claims, testSecret)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	if token == "" {
		t.Fatal("GenerateToken returned empty token")
	}
}

func TestValidateToken(t *testing.T) {
	t.Parallel()

	t.Run("valid token", func(t *testing.T) {
		t.Parallel()
		claims := ClaimsMap{
			Aud: "test.example.com",
			Iss: "example.com",
			Exp: fmt.Sprint(time.Now().Add(time.Hour).Unix()),
		}
		token, err := GenerateToken("HS256", claims, testSecret)
		if err != nil {
			t.Fatalf("GenerateToken failed: %v", err)
		}
		err = ValidateToken(token, testSecret)
		if err != nil {
			t.Fatalf("ValidateToken rejected a valid token: %v", err)
		}
	})

	t.Run("corrupt token (not 3 parts)", func(t *testing.T) {
		t.Parallel()
		err := ValidateToken("randomcorrupttokenstring", testSecret)
		if err == nil {
			t.Fatal("ValidateToken: expected error for corrupt token, got nil")
		}
		if err.Error() != CORRUPT_TOKEN {
			t.Errorf("ValidateToken error: got %q, want %q", err.Error(), CORRUPT_TOKEN)
		}
	})

	t.Run("invalid token (tampered signature)", func(t *testing.T) {
		t.Parallel()
		claims := ClaimsMap{
			Aud: "test.example.com",
			Iss: "example.com",
			Exp: fmt.Sprint(time.Now().Add(time.Hour).Unix()),
		}
		token, err := GenerateToken("HS256", claims, testSecret)
		if err != nil {
			t.Fatalf("GenerateToken failed: %v", err)
		}
		tampered := token + "tampered"
		err = ValidateToken(tampered, testSecret)
		if err == nil {
			t.Fatal("ValidateToken: expected error for tampered token, got nil")
		}
		if err.Error() != INVALID_TOKEN {
			t.Errorf("ValidateToken error: got %q, want %q", err.Error(), INVALID_TOKEN)
		}
	})

	t.Run("invalid token (wrong secret)", func(t *testing.T) {
		t.Parallel()
		claims := ClaimsMap{
			Aud: "test.example.com",
			Iss: "example.com",
			Exp: fmt.Sprint(time.Now().Add(time.Hour).Unix()),
		}
		token, err := GenerateToken("HS256", claims, testSecret)
		if err != nil {
			t.Fatalf("GenerateToken failed: %v", err)
		}
		err = ValidateToken(token, "wrong-secret")
		if err == nil {
			t.Fatal("ValidateToken: expected error for wrong secret, got nil")
		}
		if err.Error() != INVALID_TOKEN {
			t.Errorf("ValidateToken error: got %q, want %q", err.Error(), INVALID_TOKEN)
		}
	})

	t.Run("expired token (no sleep needed)", func(t *testing.T) {
		t.Parallel()
		claims := ClaimsMap{
			Aud: "test.example.com",
			Iss: "example.com",
			Exp: fmt.Sprint(time.Now().Add(-time.Minute).Unix()),
		}
		token, err := GenerateToken("HS256", claims, testSecret)
		if err != nil {
			t.Fatalf("GenerateToken failed: %v", err)
		}
		err = ValidateToken(token, testSecret)
		if err == nil {
			t.Fatal("ValidateToken: expected error for expired token, got nil")
		}
		if err.Error() != EXPIRED_TOKEN {
			t.Errorf("ValidateToken error: got %q, want %q", err.Error(), EXPIRED_TOKEN)
		}
	})
}

func TestGetSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "env-test-secret")
	got := GetSecret()
	if got != "env-test-secret" {
		t.Errorf("GetSecret: got %q, want %q", got, "env-test-secret")
	}
}
