package app

import (
	"context"
	"fmt"
	"log"
	"net"

	"genie-edgecloud-platform/internal/agentgateway"
	"genie-edgecloud-platform/internal/config"
	agentpb "genie-edgecloud-platform/internal/gen/agentpb"
	"genie-edgecloud-platform/internal/security/tlsconfig"
	"genie-edgecloud-platform/internal/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type AgentGateway struct {
	listener   net.Listener
	grpcServer *grpc.Server
	cleanup    []func() error
}

func NewAgentGateway(ctx context.Context, cfg config.Config) (*AgentGateway, error) {
	store, cleanup, err := buildStore(ctx, cfg)
	if err != nil {
		return nil, err
	}
	agentService := service.NewAgentService(store, cfg.AgentBootstrapToken)
	server := agentgateway.NewServer(agentService)

	listener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		cleanupAll(cleanup)
		return nil, fmt.Errorf("listen grpc: %w", err)
	}

	var opts []grpc.ServerOption
	if cfg.GRPCTLSEnabled {
		tlsCfg, err := tlsconfig.NewServerConfig(cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSCAFile, cfg.TLSRequireClientCert)
		if err != nil {
			cleanupAll(cleanup)
			_ = listener.Close()
			return nil, err
		}
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsCfg)))
	}
	grpcServer := grpc.NewServer(opts...)
	agentpb.RegisterAgentGatewayServer(grpcServer, server)
	return &AgentGateway{
		listener:   listener,
		grpcServer: grpcServer,
		cleanup:    cleanup,
	}, nil
}

func (g *AgentGateway) Run(ctx context.Context) error {
	defer cleanupAll(g.cleanup)
	go func() {
		<-ctx.Done()
		g.grpcServer.GracefulStop()
		_ = g.listener.Close()
	}()
	log.Printf("agent-gateway listening on %s", g.listener.Addr().String())
	return g.grpcServer.Serve(g.listener)
}
