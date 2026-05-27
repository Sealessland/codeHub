package service

import (
	"context"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"
)

type NodeService struct {
	store Store
}

func NewNodeService(store Store) *NodeService {
	return &NodeService{store: store}
}

type RegisterNodeInput struct {
	Name          string
	NodeType      string
	Region        string
	Tags          map[string]string
	CPUQuota      int
	MemoryQuotaMB int
	SecurityLevel string
}

type HeartbeatInput struct {
	CPUUsed      int
	MemoryUsedMB int
}

func (s *NodeService) Register(ctx context.Context, input RegisterNodeInput) (core.Node, error) {
	if input.NodeType != core.NodeTypeCloud && input.NodeType != core.NodeTypeEdge {
		return core.Node{}, apperr.Validation("node_type must be cloud or edge")
	}
	if strings.TrimSpace(input.Name) == "" {
		return core.Node{}, apperr.Validation("node name is required")
	}
	now := time.Now().UTC()
	node := core.Node{
		ID:            newID("node"),
		Name:          strings.TrimSpace(input.Name),
		NodeType:      input.NodeType,
		Region:        strings.TrimSpace(input.Region),
		Status:        core.NodeStatusOnline,
		Tags:          cloneStringMap(input.Tags),
		CPUQuota:      input.CPUQuota,
		MemoryQuotaMB: input.MemoryQuotaMB,
		LastHeartbeat: now,
		SecurityLevel: normalizeSecurityLevel(input.SecurityLevel),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if node.CPUQuota <= 0 || node.MemoryQuotaMB <= 0 {
		return core.Node{}, apperr.Validation("node resources must be positive")
	}
	if err := s.store.CreateNode(ctx, node); err != nil {
		return core.Node{}, err
	}
	return node, nil
}

func (s *NodeService) Heartbeat(ctx context.Context, nodeID string, input HeartbeatInput) (core.Node, error) {
	node, err := s.store.GetNode(ctx, nodeID)
	if err != nil {
		return core.Node{}, err
	}
	node.CPUUsed = input.CPUUsed
	node.MemoryUsedMB = input.MemoryUsedMB
	node.LastHeartbeat = time.Now().UTC()
	if node.Status == core.NodeStatusOffline || node.Status == core.NodeStatusUnhealthy {
		node.Status = core.NodeStatusOnline
	}
	node.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateNode(ctx, node); err != nil {
		return core.Node{}, err
	}
	return node, nil
}

func (s *NodeService) List(ctx context.Context) ([]core.Node, error) {
	return s.store.ListNodes(ctx)
}

func normalizeSecurityLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "high":
		return "high"
	case "medium":
		return "medium"
	default:
		return "low"
	}
}

func cloneStringMap(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	target := make(map[string]string, len(source))
	for key, value := range source {
		target[key] = value
	}
	return target
}
