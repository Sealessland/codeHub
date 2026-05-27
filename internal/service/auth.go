package service

import (
	"context"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/auth"
	"genie-edgecloud-platform/internal/core"
)

type AuthService struct {
	store        Store
	tokenManager *auth.TokenManager
}

func NewAuthService(store Store, tokenManager *auth.TokenManager) *AuthService {
	return &AuthService{store: store, tokenManager: tokenManager}
}

func (s *AuthService) Register(ctx context.Context, username, password string) (core.User, string, error) {
	username = strings.TrimSpace(username)
	if len(username) < 3 {
		return core.User{}, "", apperr.Validation("username must be at least 3 characters")
	}
	if len(password) < 8 {
		return core.User{}, "", apperr.Validation("password must be at least 8 characters")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return core.User{}, "", apperr.Internal("failed to hash password")
	}
	user := core.User{
		ID:           newID("usr"),
		Username:     username,
		PasswordHash: hash,
		Role:         core.RoleOwner,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.store.CreateUser(ctx, user); err != nil {
		return core.User{}, "", err
	}
	token, err := s.tokenManager.Issue(user)
	if err != nil {
		return core.User{}, "", apperr.Internal("failed to issue token")
	}
	return user, token, nil
}

func (s *AuthService) Login(ctx context.Context, username, password string) (core.User, string, error) {
	user, err := s.store.GetUserByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return core.User{}, "", apperr.Unauthorized("invalid username or password")
	}
	if !auth.VerifyPassword(user.PasswordHash, password) {
		return core.User{}, "", apperr.Unauthorized("invalid username or password")
	}
	token, err := s.tokenManager.Issue(user)
	if err != nil {
		return core.User{}, "", apperr.Internal("failed to issue token")
	}
	return user, token, nil
}
