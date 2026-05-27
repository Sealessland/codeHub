package service

import (
	"context"
	"testing"
	"time"

	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/store/memory"
)

func TestSchedulerDispatchesTaskToEligibleCloudNode(t *testing.T) {
	store := memory.NewStore()
	cfg := config.Config{
		TaskExecutionDuration:   20 * time.Millisecond,
		NodeMonitorInterval:     time.Second,
		HeartbeatUnhealthyAfter: time.Second,
		HeartbeatOfflineAfter:   2 * time.Second,
	}
	scheduler := NewScheduler(store, cfg, nil)
	taskService := NewTaskService(store, scheduler, "")
	workspaceService := NewWorkspaceService(store)
	nodeService := NewNodeService(store)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go scheduler.Run(ctx)

	workspace, err := workspaceService.Create(ctx, "usr_demo", "demo")
	if err != nil {
		t.Fatalf("Create workspace error = %v", err)
	}

	_, err = nodeService.Register(ctx, RegisterNodeInput{
		Name:          "cloud-a",
		NodeType:      core.NodeTypeCloud,
		Region:        "cn",
		Tags:          map[string]string{"camera": "true"},
		CPUQuota:      4,
		MemoryQuotaMB: 8192,
		SecurityLevel: "high",
	})
	if err != nil {
		t.Fatalf("Register node error = %v", err)
	}

	task, err := taskService.Create(ctx, CreateTaskInput{
		WorkspaceID:   workspace.ID,
		TaskName:      "cloud-job",
		TargetPolicy:  core.TargetCloud,
		Resource:      core.ResourceRequest{CPU: 1, MemoryMB: 512},
		Runtime:       core.RuntimeSpec{Type: "shell", Command: "echo ok"},
		RequiredTags:  map[string]string{"camera": "true"},
		CreatedBy:     "usr_demo",
		SecurityLevel: "medium",
	})
	if err != nil {
		t.Fatalf("Create task error = %v", err)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		stored, _, err := taskService.Get(ctx, task.ID)
		if err != nil {
			t.Fatalf("Get task error = %v", err)
		}
		if stored.Status == core.TaskStatusSucceeded {
			if stored.AssignedNode == "" {
				t.Fatal("expected assigned node")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("task did not reach succeeded state before timeout")
}
