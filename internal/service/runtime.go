package service

import (
	"context"
	"time"

	"genie-edgecloud-platform/internal/core"
)

func reserveNodeResources(ctx context.Context, store Store, node core.Node, task core.Task) error {
	node.CPUUsed += task.TaskSpec.Resource.CPU
	node.MemoryUsedMB += task.TaskSpec.Resource.MemoryMB
	node.Status = core.NodeStatusBusy
	node.UpdatedAt = time.Now().UTC()
	return store.UpdateNode(ctx, node)
}

func releaseNodeResources(ctx context.Context, store Store, node core.Node, task core.Task) error {
	node.CPUUsed -= task.TaskSpec.Resource.CPU
	if node.CPUUsed < 0 {
		node.CPUUsed = 0
	}
	node.MemoryUsedMB -= task.TaskSpec.Resource.MemoryMB
	if node.MemoryUsedMB < 0 {
		node.MemoryUsedMB = 0
	}
	node.Status = core.NodeStatusOnline
	node.UpdatedAt = time.Now().UTC()
	return store.UpdateNode(ctx, node)
}
