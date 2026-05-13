package jwt_test

import (
	"testing"
	"time"

	pjwt "github.com/majh/park-link/internal/platform/jwt"
)

func TestIssueAndParse(t *testing.T) {
	m := pjwt.NewManager("secret", time.Hour)
	tok, err := m.Issue(42)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	uid, err := m.Parse(tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if uid != 42 {
		t.Fatalf("uid = %d, want 42", uid)
	}
}

func TestParseRejectsExpired(t *testing.T) {
	m := pjwt.NewManager("secret", -time.Hour) // already expired
	tok, err := m.Issue(1)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := m.Parse(tok); err == nil {
		t.Fatal("expected error for expired token")
	}
}

func TestParseRejectsWrongSecret(t *testing.T) {
	tok, err := pjwt.NewManager("secret-a", time.Hour).Issue(1)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := pjwt.NewManager("secret-b", time.Hour).Parse(tok); err == nil {
		t.Fatal("expected error for wrong secret")
	}
}
