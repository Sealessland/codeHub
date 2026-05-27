package agentgateway

import (
	"context"
	"net/http"

	"genie-edgecloud-platform/internal/apperr"
	agentpb "genie-edgecloud-platform/internal/gen/agentpb"
	"genie-edgecloud-platform/internal/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	agentpb.UnimplementedAgentGatewayServer
	agentService *service.AgentService
}

func NewServer(agentService *service.AgentService) *Server {
	return &Server{agentService: agentService}
}

func (s *Server) RegisterAgent(ctx context.Context, req *agentpb.RegisterAgentRequest) (*agentpb.RegisterAgentResponse, error) {
	node, token, err := s.agentService.Register(ctx, service.AgentRegisterInput{
		BootstrapToken: req.GetBootstrapToken(),
		Name:           req.GetName(),
		Region:         req.GetRegion(),
		Tags:           req.GetTags(),
		CPUQuota:       int(req.GetCpuTotal()),
		MemoryQuotaMB:  int(req.GetMemoryTotalMb()),
		SecurityLevel:  req.GetSecurityLevel(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &agentpb.RegisterAgentResponse{
		NodeId:     node.ID,
		AgentToken: token,
	}, nil
}

func (s *Server) Heartbeat(ctx context.Context, req *agentpb.HeartbeatRequest) (*agentpb.HeartbeatResponse, error) {
	node, err := s.agentService.Heartbeat(ctx, service.AgentHeartbeatInput{
		NodeID:       req.GetNodeId(),
		AgentToken:   req.GetAgentToken(),
		CPUUsed:      int(req.GetCpuUsed()),
		MemoryUsedMB: int(req.GetMemoryUsedMb()),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &agentpb.HeartbeatResponse{Status: node.Status}, nil
}

func (s *Server) ClaimTask(ctx context.Context, req *agentpb.ClaimTaskRequest) (*agentpb.ClaimTaskResponse, error) {
	task, run, ok, err := s.agentService.ClaimTask(ctx, req.GetNodeId(), req.GetAgentToken())
	if err != nil {
		return nil, toStatus(err)
	}
	if !ok {
		return &agentpb.ClaimTaskResponse{Available: false}, nil
	}
	return &agentpb.ClaimTaskResponse{
		Available:   true,
		TaskId:      task.ID,
		RunId:       run.ID,
		RuntimeType: task.TaskSpec.Runtime.Type,
		Command:     task.TaskSpec.Runtime.Command,
	}, nil
}

func (s *Server) AppendTaskLog(ctx context.Context, req *agentpb.TaskLogRequest) (*agentpb.TaskLogResponse, error) {
	if err := s.agentService.AppendTaskLog(ctx, req.GetNodeId(), req.GetAgentToken(), req.GetTaskId(), req.GetRunId(), req.GetContent()); err != nil {
		return nil, toStatus(err)
	}
	return &agentpb.TaskLogResponse{Status: "ok"}, nil
}

func (s *Server) CompleteTask(ctx context.Context, req *agentpb.CompleteTaskRequest) (*agentpb.CompleteTaskResponse, error) {
	_, err := s.agentService.CompleteTask(ctx, service.AgentTaskResultInput{
		NodeID:       req.GetNodeId(),
		AgentToken:   req.GetAgentToken(),
		TaskID:       req.GetTaskId(),
		RunID:        req.GetRunId(),
		Status:       req.GetStatus(),
		Result:       req.GetResult(),
		ErrorMessage: req.GetErrorMessage(),
		Logs:         req.GetLogs(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &agentpb.CompleteTaskResponse{Status: "ok"}, nil
}

func toStatus(err error) error {
	switch apperr.Status(err) {
	case http.StatusBadRequest:
		return status.Error(codes.InvalidArgument, apperr.Message(err))
	case http.StatusUnauthorized:
		return status.Error(codes.Unauthenticated, apperr.Message(err))
	case http.StatusForbidden:
		return status.Error(codes.PermissionDenied, apperr.Message(err))
	case http.StatusNotFound:
		return status.Error(codes.NotFound, apperr.Message(err))
	case http.StatusConflict:
		return status.Error(codes.FailedPrecondition, apperr.Message(err))
	default:
		return status.Error(codes.Internal, apperr.Message(err))
	}
}
