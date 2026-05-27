package config

import "time"

type AgentConfig struct {
	Transport             string
	BaseURL               string
	GRPCAddr              string
	AgentBusBackend       string
	RocketMQNameServers   string
	RocketMQTopic         string
	RocketMQProducerGroup string
	BootstrapToken        string
	Name                  string
	Region                string
	CPUQuota              int
	MemoryQuotaMB         int
	SecurityLevel         string
	Tags                  string
	SandboxBackend        string
	OpenShellBin          string
	SandboxRoot           string
	KeepWorkspace         bool
	TLSEnabled            bool
	TLSCAFile             string
	TLSCertFile           string
	TLSKeyFile            string
	TLSServerName         string
	HeartbeatEvery        time.Duration
	PollEvery             time.Duration
	RequestTimeout        time.Duration
	CommandTimeout        time.Duration
}

func FromAgentEnv() AgentConfig {
	return AgentConfig{
		Transport:             envString("AGENT_TRANSPORT", "http"),
		BaseURL:               envString("API_BASE_URL", "http://127.0.0.1:8080"),
		GRPCAddr:              envString("AGENT_GRPC_ADDR", "127.0.0.1:9090"),
		AgentBusBackend:       envString("AGENT_BUS_BACKEND", ""),
		RocketMQNameServers:   envString("ROCKETMQ_NAMESERVERS", ""),
		RocketMQTopic:         envString("ROCKETMQ_TOPIC", "codeagent.events"),
		RocketMQProducerGroup: envString("ROCKETMQ_PRODUCER_GROUP", "codeagent-hub-agent"),
		BootstrapToken:        envString("AGENT_BOOTSTRAP_TOKEN", "bootstrap-dev-token"),
		Name:                  envString("AGENT_NAME", ""),
		Region:                envString("AGENT_REGION", "local"),
		CPUQuota:              envInt("AGENT_CPU_TOTAL", 2),
		MemoryQuotaMB:         envInt("AGENT_MEMORY_TOTAL_MB", 2048),
		SecurityLevel:         envString("AGENT_SECURITY_LEVEL", "medium"),
		Tags:                  envString("AGENT_TAGS", ""),
		SandboxBackend:        envString("AGENT_SANDBOX_BACKEND", "local"),
		OpenShellBin:          envString("AGENT_OPENSHELL_BIN", "openshell"),
		SandboxRoot:           envString("AGENT_SANDBOX_ROOT", "/tmp/codeagent-hub"),
		KeepWorkspace:         envBool("AGENT_KEEP_WORKSPACE", false),
		TLSEnabled:            envBool("AGENT_TLS_ENABLED", false),
		TLSCAFile:             envString("AGENT_TLS_CA_FILE", ""),
		TLSCertFile:           envString("AGENT_TLS_CERT_FILE", ""),
		TLSKeyFile:            envString("AGENT_TLS_KEY_FILE", ""),
		TLSServerName:         envString("AGENT_TLS_SERVER_NAME", ""),
		HeartbeatEvery:        envDuration("AGENT_HEARTBEAT_INTERVAL", 5*time.Second),
		PollEvery:             envDuration("AGENT_POLL_INTERVAL", 1*time.Second),
		RequestTimeout:        envDuration("AGENT_REQUEST_TIMEOUT", 10*time.Second),
		CommandTimeout:        envDuration("AGENT_COMMAND_TIMEOUT", 30*time.Second),
	}
}
