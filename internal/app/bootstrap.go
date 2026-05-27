package app

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"

	"genie-edgecloud-platform/internal/audit"
	"genie-edgecloud-platform/internal/audit/mongologger"
	"genie-edgecloud-platform/internal/auth"
	"genie-edgecloud-platform/internal/cache/redisscheduler"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/database"
	"genie-edgecloud-platform/internal/httpapi"
	"genie-edgecloud-platform/internal/outbox"
	rabbitdispatcher "genie-edgecloud-platform/internal/queue/rabbitmq"
	"genie-edgecloud-platform/internal/security/tlsconfig"
	"genie-edgecloud-platform/internal/service"
	"genie-edgecloud-platform/internal/store/memory"
	pgstore "genie-edgecloud-platform/internal/store/postgres"
)

type ControlPlane struct {
	cfg         config.Config
	scheduler   *service.Scheduler
	dispatcher  service.Dispatcher
	outboxRelay *outbox.Relay
	httpServer  *http.Server
	cleanup     []func() error
}

type SchedulerWorker struct {
	cfg        config.Config
	scheduler  *service.Scheduler
	dispatcher service.Dispatcher
	consumer   *rabbitdispatcher.Consumer
	cleanup    []func() error
}

func NewControlPlane(ctx context.Context, cfg config.Config) (*ControlPlane, error) {
	store, cleanup, err := buildStore(ctx, cfg)
	if err != nil {
		return nil, err
	}

	state, stateCleanup, err := buildSchedulerState(ctx, cfg)
	if err != nil {
		cleanupAll(cleanup)
		return nil, err
	}
	cleanup = append(cleanup, stateCleanup...)

	scheduler := service.NewScheduler(store, cfg, state)
	dispatcher, dispatcherCleanup, err := buildDispatcher(cfg, scheduler)
	if err != nil {
		cleanupAll(cleanup)
		return nil, err
	}

	tokenManager := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)
	authService := service.NewAuthService(store, tokenManager)
	workspaceService := service.NewWorkspaceService(store)
	nodeService := service.NewNodeService(store)
	agentService := service.NewAgentService(store, cfg.AgentBootstrapToken)
	taskService := service.NewTaskService(store, dispatcher, cfg.TaskSecretKey)
	auditLogger, auditCleanup, err := buildAuditLogger(ctx, cfg)
	if err != nil {
		cleanupAll(cleanup)
		return nil, err
	}
	cleanup = append(cleanup, auditCleanup...)

	var relay *outbox.Relay
	if repository := buildOutboxRepository(cfg, store); repository != nil {
		relay = outbox.NewRelay(cfg, repository, dispatcher)
	}

	server := httpapi.NewServer(cfg, authService, workspaceService, nodeService, agentService, taskService, tokenManager, auditLogger)
	return &ControlPlane{
		cfg:         cfg,
		scheduler:   scheduler,
		dispatcher:  dispatcher,
		outboxRelay: relay,
		httpServer: &http.Server{
			Addr:    cfg.HTTPAddr,
			Handler: server.Routes(),
		},
		cleanup: append(cleanup, dispatcherCleanup...),
	}, nil
}

func (c *ControlPlane) Run(ctx context.Context) error {
	defer cleanupAll(c.cleanup)

	if c.cfg.EnableInProcessSchedule && c.scheduler != nil {
		go c.scheduler.RunDispatchLoop(ctx)
		go c.scheduler.RunRetryPoller(ctx, c.dispatcher)
	}
	if c.cfg.EnableNodeMonitor && c.scheduler != nil {
		go c.scheduler.RunNodeMonitor(ctx)
	}
	if c.outboxRelay != nil {
		go c.outboxRelay.Run(ctx)
	}
	go c.shutdownOnContext(ctx)

	log.Printf("api-server listening on %s", c.cfg.HTTPAddr)
	if c.cfg.HTTPTLSEnabled {
		tlsCfg, err := tlsconfig.NewServerConfig(c.cfg.TLSCertFile, c.cfg.TLSKeyFile, c.cfg.TLSCAFile, c.cfg.TLSRequireClientCert)
		if err != nil {
			return err
		}
		c.httpServer.TLSConfig = tlsCfg
		if err := c.httpServer.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	}
	if err := c.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func NewSchedulerWorker(ctx context.Context, cfg config.Config) (*SchedulerWorker, error) {
	store, cleanup, err := buildStore(ctx, cfg)
	if err != nil {
		return nil, err
	}
	state, stateCleanup, err := buildSchedulerState(ctx, cfg)
	if err != nil {
		cleanupAll(cleanup)
		return nil, err
	}
	cleanup = append(cleanup, stateCleanup...)
	scheduler := service.NewScheduler(store, cfg, state)
	dispatcher, dispatcherCleanup, err := buildDispatcher(cfg, scheduler)
	if err != nil {
		cleanupAll(cleanup)
		return nil, err
	}
	cleanup = append(cleanup, dispatcherCleanup...)

	var consumer *rabbitdispatcher.Consumer
	if cfg.QueueBackend == "rabbitmq" {
		consumer, err = rabbitdispatcher.NewConsumer(cfg)
		if err != nil {
			cleanupAll(cleanup)
			return nil, err
		}
		cleanup = append(cleanup, consumer.Close)
	}

	return &SchedulerWorker{
		cfg:        cfg,
		scheduler:  scheduler,
		dispatcher: dispatcher,
		consumer:   consumer,
		cleanup:    cleanup,
	}, nil
}

func (w *SchedulerWorker) Run(ctx context.Context) error {
	defer cleanupAll(w.cleanup)

	if w.cfg.EnableNodeMonitor {
		go w.scheduler.RunNodeMonitor(ctx)
	}
	if w.consumer != nil {
		go w.scheduler.RunRetryPoller(ctx, w.dispatcher)
		return w.consumer.Run(ctx, w.scheduler.ScheduleTask, func(taskID string) {
			_ = w.scheduler.Cancel(taskID)
		})
	}
	w.scheduler.Run(ctx)
	return nil
}

func RunMigrations(ctx context.Context, cfg config.Config) error {
	if cfg.StoreBackend != "postgres" {
		return fmt.Errorf("migrations require STORE_BACKEND=postgres")
	}
	store, err := pgstore.NewStore(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()
	return database.Migrate(ctx, store.DB(), cfg.MigrationsDir)
}

func (c *ControlPlane) shutdownOnContext(ctx context.Context) {
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), c.cfg.ShutdownTimeout)
	defer cancel()
	_ = c.httpServer.Shutdown(shutdownCtx)
}

func buildStore(ctx context.Context, cfg config.Config) (service.Store, []func() error, error) {
	switch cfg.StoreBackend {
	case "", "memory":
		return memory.NewStore(), nil, nil
	case "postgres":
		store, err := pgstore.NewStore(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, nil, err
		}
		if cfg.AutoMigrate {
			if err := database.Migrate(ctx, store.DB(), cfg.MigrationsDir); err != nil {
				_ = store.Close()
				return nil, nil, err
			}
		}
		return store, []func() error{store.Close}, nil
	default:
		return nil, nil, fmt.Errorf("unsupported store backend: %s", cfg.StoreBackend)
	}
}

func buildDispatcher(cfg config.Config, scheduler *service.Scheduler) (service.Dispatcher, []func() error, error) {
	switch cfg.QueueBackend {
	case "", "memory":
		return scheduler, nil, nil
	case "rabbitmq":
		dispatcher, err := rabbitdispatcher.NewDispatcher(cfg)
		if err != nil {
			return nil, nil, err
		}
		return dispatcher, []func() error{dispatcher.Close}, nil
	default:
		return nil, nil, fmt.Errorf("unsupported queue backend: %s", cfg.QueueBackend)
	}
}

func buildSchedulerState(ctx context.Context, cfg config.Config) (service.SchedulerState, []func() error, error) {
	if cfg.RedisURL == "" {
		return nil, nil, nil
	}
	state, err := redisscheduler.NewState(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	return state, []func() error{state.Close}, nil
}

func buildOutboxRepository(cfg config.Config, store service.Store) *pgstore.OutboxRepository {
	if cfg.StoreBackend != "postgres" || cfg.QueueBackend != "rabbitmq" {
		return nil
	}
	pg, ok := store.(*pgstore.Store)
	if !ok {
		return nil
	}
	return pgstore.NewOutboxRepository(pg.DB())
}

func buildAuditLogger(ctx context.Context, cfg config.Config) (audit.Logger, []func() error, error) {
	if cfg.MongoURI == "" {
		return audit.NoopLogger{}, nil, nil
	}
	logger, err := mongologger.New(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	return logger, []func() error{
		func() error { return logger.Close(context.Background()) },
	}, nil
}

func cleanupAll(cleaners []func() error) {
	for i := len(cleaners) - 1; i >= 0; i-- {
		if err := cleaners[i](); err != nil && err != sql.ErrConnDone {
			log.Printf("cleanup error: %v", err)
		}
	}
}
