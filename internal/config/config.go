package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	StoreBackend            string
	QueueBackend            string
	DatabaseURL             string
	RabbitMQURL             string
	RedisURL                string
	RocketMQNameServers     string
	RocketMQTopic           string
	RocketMQProducerGroup   string
	AgentBusBackend         string
	MongoURI                string
	MongoDatabase           string
	MongoCollection         string
	RedisKeyPrefix          string
	TaskQueueName           string
	CancelQueueName         string
	QueuePrefetch           int
	MaxScheduleRetries      int
	ScheduleLockTTL         time.Duration
	RetryBaseDelay          time.Duration
	RetryMaxDelay           time.Duration
	RetryPollInterval       time.Duration
	RetryPollLockTTL        time.Duration
	RetryBatchSize          int
	OutboxPollInterval      time.Duration
	OutboxBatchSize         int
	OutboxLeaseTTL          time.Duration
	GRPCAddr                string
	GRPCTLSEnabled          bool
	HTTPTLSEnabled          bool
	TLSCertFile             string
	TLSKeyFile              string
	TLSCAFile               string
	TLSServerName           string
	TLSRequireClientCert    bool
	TaskSecretKey           string
	EnableInProcessSchedule bool
	EnableNodeMonitor       bool
	AutoMigrate             bool
	MigrationsDir           string
	HTTPAddr                string
	JWTSecret               string
	AgentBootstrapToken     string
	TokenTTL                time.Duration
	TaskExecutionDuration   time.Duration
	NodeMonitorInterval     time.Duration
	HeartbeatUnhealthyAfter time.Duration
	HeartbeatOfflineAfter   time.Duration
	ShutdownTimeout         time.Duration
}

func FromEnv() Config {
	return Config{
		StoreBackend:            envString("STORE_BACKEND", "memory"),
		QueueBackend:            envString("QUEUE_BACKEND", "memory"),
		DatabaseURL:             envString("DATABASE_URL", ""),
		RabbitMQURL:             envString("RABBITMQ_URL", ""),
		RedisURL:                envString("REDIS_URL", ""),
		RocketMQNameServers:     envString("ROCKETMQ_NAMESERVERS", ""),
		RocketMQTopic:           envString("ROCKETMQ_TOPIC", "codeagent.events"),
		RocketMQProducerGroup:   envString("ROCKETMQ_PRODUCER_GROUP", "codeagent-hub"),
		AgentBusBackend:         envString("AGENT_BUS_BACKEND", ""),
		MongoURI:                envString("MONGO_URI", ""),
		MongoDatabase:           envString("MONGO_DATABASE", "genie"),
		MongoCollection:         envString("MONGO_COLLECTION", "audit_events"),
		RedisKeyPrefix:          envString("REDIS_KEY_PREFIX", "genie"),
		TaskQueueName:           envString("TASK_QUEUE_NAME", "task.pending.queue"),
		CancelQueueName:         envString("CANCEL_QUEUE_NAME", "task.cancel.queue"),
		QueuePrefetch:           envInt("QUEUE_PREFETCH", 16),
		MaxScheduleRetries:      envInt("MAX_SCHEDULE_RETRIES", 0),
		ScheduleLockTTL:         envDuration("SCHEDULE_LOCK_TTL", 15*time.Second),
		RetryBaseDelay:          envDuration("RETRY_BASE_DELAY", 2*time.Second),
		RetryMaxDelay:           envDuration("RETRY_MAX_DELAY", 30*time.Second),
		RetryPollInterval:       envDuration("RETRY_POLL_INTERVAL", 1*time.Second),
		RetryPollLockTTL:        envDuration("RETRY_POLL_LOCK_TTL", 2*time.Second),
		RetryBatchSize:          envInt("RETRY_BATCH_SIZE", 32),
		OutboxPollInterval:      envDuration("OUTBOX_POLL_INTERVAL", 1*time.Second),
		OutboxBatchSize:         envInt("OUTBOX_BATCH_SIZE", 64),
		OutboxLeaseTTL:          envDuration("OUTBOX_LEASE_TTL", 10*time.Second),
		GRPCAddr:                envString("GRPC_ADDR", ":9090"),
		GRPCTLSEnabled:          envBool("GRPC_TLS_ENABLED", false),
		HTTPTLSEnabled:          envBool("HTTP_TLS_ENABLED", false),
		TLSCertFile:             envString("TLS_CERT_FILE", ""),
		TLSKeyFile:              envString("TLS_KEY_FILE", ""),
		TLSCAFile:               envString("TLS_CA_FILE", ""),
		TLSServerName:           envString("TLS_SERVER_NAME", ""),
		TLSRequireClientCert:    envBool("TLS_REQUIRE_CLIENT_CERT", false),
		TaskSecretKey:           envString("TASK_SECRET_KEY", ""),
		EnableInProcessSchedule: envBool("ENABLE_IN_PROCESS_SCHEDULER", true),
		EnableNodeMonitor:       envBool("ENABLE_NODE_MONITOR", true),
		AutoMigrate:             envBool("AUTO_MIGRATE", false),
		MigrationsDir:           envString("MIGRATIONS_DIR", "./migrations"),
		HTTPAddr:                envString("HTTP_ADDR", ":8080"),
		JWTSecret:               envString("JWT_SECRET", "change-me-in-production"),
		AgentBootstrapToken:     envString("AGENT_BOOTSTRAP_TOKEN", "bootstrap-dev-token"),
		TokenTTL:                envDuration("TOKEN_TTL", 24*time.Hour),
		TaskExecutionDuration:   envDuration("TASK_EXECUTION_DURATION", 3*time.Second),
		NodeMonitorInterval:     envDuration("NODE_MONITOR_INTERVAL", 5*time.Second),
		HeartbeatUnhealthyAfter: envDuration("HEARTBEAT_UNHEALTHY_AFTER", 15*time.Second),
		HeartbeatOfflineAfter:   envDuration("HEARTBEAT_OFFLINE_AFTER", 60*time.Second),
		ShutdownTimeout:         envDuration("SHUTDOWN_TIMEOUT", 5*time.Second),
	}
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return fallback
}
