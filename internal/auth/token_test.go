package auth

import (
	"testing"
	"time"

	"genie-edgecloud-platform/internal/core"
)

func TestTokenManagerIssueAndParse(t *testing.T) {
	manager := NewTokenManager("test-secret", time.Hour)
	token, err := manager.Issue(core.User{
		ID:       "usr_123",
		Username: "alice",
		Role:     core.RoleOwner,
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	claims, err := manager.Parse(token)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if claims.UserID != "usr_123" || claims.Username != "alice" || claims.Role != core.RoleOwner {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}
