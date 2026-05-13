package wechat_test

import (
	"context"
	"testing"

	"github.com/majh/park-link/internal/platform/wechat"
)

func TestStubClientIsDeterministic(t *testing.T) {
	c := wechat.NewStubClient()
	a, err := c.ExchangeCode(context.Background(), "abc")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if a.OpenID != "stub-openid-abc" {
		t.Fatalf("openid = %q, want stub-openid-abc", a.OpenID)
	}
	b, _ := c.ExchangeCode(context.Background(), "abc")
	if *a != *b {
		t.Fatalf("stub not deterministic: %+v vs %+v", a, b)
	}
}

func TestStubClientRejectsEmptyCode(t *testing.T) {
	if _, err := wechat.NewStubClient().ExchangeCode(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty code")
	}
}
