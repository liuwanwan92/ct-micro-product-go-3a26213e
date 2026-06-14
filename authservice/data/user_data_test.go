package data

import (
	"fmt"
	"sync/atomic"
	"testing"
)

var testSeq int64

func TestGetUserObject_seedUsers(t *testing.T) {
	t.Parallel()

	t.Run("existing user abc@gmail.com", func(t *testing.T) {
		t.Parallel()
		usr, exists := GetUserObject("abc@gmail.com")
		if !exists {
			t.Fatal("GetUserObject: seed user abc@gmail.com not found")
		}
		if usr.email != "abc@gmail.com" {
			t.Errorf("email: got %q, want %q", usr.email, "abc@gmail.com")
		}
		if usr.username != "abc12" {
			t.Errorf("username: got %q, want %q", usr.username, "abc12")
		}
		if usr.fullname != "abc def" {
			t.Errorf("fullname: got %q, want %q", usr.fullname, "abc def")
		}
	})

	t.Run("existing user chekme@example.com", func(t *testing.T) {
		t.Parallel()
		usr, exists := GetUserObject("chekme@example.com")
		if !exists {
			t.Fatal("GetUserObject: seed user chekme@example.com not found")
		}
		if usr.username != "checkme34" {
			t.Errorf("username: got %q, want %q", usr.username, "checkme34")
		}
	})

	t.Run("non-existent user", func(t *testing.T) {
		t.Parallel()
		_, exists := GetUserObject("nonexistent@example.com")
		if exists {
			t.Fatal("GetUserObject: expected false for non-existent user, got true")
		}
	})
}

func TestValidatePasswordHash(t *testing.T) {
	t.Parallel()

	t.Run("correct password", func(t *testing.T) {
		t.Parallel()
		usr, exists := GetUserObject("abc@gmail.com")
		if !exists {
			t.Fatal("seed user abc@gmail.com not found")
		}
		if !usr.ValidatePasswordHash("hashedme1") {
			t.Error("ValidatePasswordHash: rejected correct hash 'hashedme1' for abc@gmail.com")
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		t.Parallel()
		usr, exists := GetUserObject("abc@gmail.com")
		if !exists {
			t.Fatal("seed user abc@gmail.com not found")
		}
		if usr.ValidatePasswordHash("wronghash") {
			t.Error("ValidatePasswordHash: accepted incorrect hash 'wronghash' for abc@gmail.com")
		}
	})
}

// AddUserObject tests are NOT parallel-safe because they mutate a global slice.
// Each test case uses unique email+username to avoid cross-case interference.
func TestAddUserObject(t *testing.T) {
	t.Run("add new user", func(t *testing.T) {
		seq := atomic.AddInt64(&testSeq, 1)
		email := fmt.Sprintf("new-test-user-%d@example.com", seq)
		uname := fmt.Sprintf("newtest%d", seq)
		ok := AddUserObject(email, uname, "hash1", "New User", 0)
		if !ok {
			t.Fatalf("AddUserObject: returned false for new unique user (email=%s, username=%s)", email, uname)
		}
		usr, exists := GetUserObject(email)
		if !exists {
			t.Fatalf("GetUserObject: user %s not found after AddUserObject succeeded", email)
		}
		if usr.username != uname {
			t.Errorf("username: got %q, want %q", usr.username, uname)
		}
	})

	t.Run("duplicate email rejected", func(t *testing.T) {
		ok := AddUserObject("abc@gmail.com", "uniqueusername99", "hash2", "Dup Email", 0)
		if ok {
			t.Error("AddUserObject: should reject duplicate email abc@gmail.com, returned true")
		}
	})

	t.Run("duplicate username rejected", func(t *testing.T) {
		ok := AddUserObject("unique-dup-test@example.com", "abc12", "hash3", "Dup Username", 0)
		if ok {
			t.Error("AddUserObject: should reject duplicate username 'abc12', returned true")
		}
	})
}
