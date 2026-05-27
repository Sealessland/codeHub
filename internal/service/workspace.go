package service

import (
	"context"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"
)

type WorkspaceService struct {
	store Store
}

func NewWorkspaceService(store Store) *WorkspaceService {
	return &WorkspaceService{store: store}
}

func (s *WorkspaceService) Create(ctx context.Context, userID, name string) (core.Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return core.Workspace{}, apperr.Validation("workspace name is required")
	}
	now := time.Now().UTC()
	workspace := core.Workspace{
		ID:        newID("ws"),
		Name:      name,
		OwnerID:   userID,
		CreatedAt: now,
	}
	member := core.WorkspaceMember{
		ID:          newID("wsm"),
		WorkspaceID: workspace.ID,
		UserID:      userID,
		Role:        core.RoleOwner,
		CreatedAt:   now,
	}
	if err := s.store.CreateWorkspace(ctx, workspace, member); err != nil {
		return core.Workspace{}, err
	}
	return workspace, nil
}

func (s *WorkspaceService) ListByUser(ctx context.Context, userID string) ([]core.Workspace, error) {
	return s.store.ListWorkspacesByUser(ctx, userID)
}

func (s *WorkspaceService) EnsureMembership(ctx context.Context, workspaceID, userID string) error {
	ok, err := s.store.UserInWorkspace(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.Forbidden("workspace access denied")
	}
	return nil
}
