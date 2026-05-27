package edgeagent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/codeagent"
	"genie-edgecloud-platform/internal/codeagentbus"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	agentpb "genie-edgecloud-platform/internal/gen/agentpb"
	rocketmqbus "genie-edgecloud-platform/internal/queue/rocketmq"
	"genie-edgecloud-platform/internal/security/tlsconfig"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

type Runner struct {
	cfg        config.AgentConfig
	client     *http.Client
	grpcConn   *grpc.ClientConn
	grpcClient agentpb.AgentGatewayClient
	agentBus   codeagentbus.Publisher
}

type registerResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Node struct {
			ID string `json:"id"`
		} `json:"node"`
		AgentToken string `json:"agent_token"`
	} `json:"data"`
}

type claimResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Available bool         `json:"available"`
		Task      core.Task    `json:"task"`
		Run       core.TaskRun `json:"run"`
	} `json:"data"`
}

func NewRunner(cfg config.AgentConfig) *Runner {
	httpClient := &http.Client{
		Timeout: cfg.RequestTimeout,
	}
	if cfg.TLSEnabled {
		if tlsCfg, err := tlsconfig.NewClientConfig(cfg.TLSCAFile, cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSServerName); err == nil {
			httpClient.Transport = &http.Transport{TLSClientConfig: tlsCfg}
		}
	}
	return &Runner{
		cfg:      cfg,
		client:   httpClient,
		agentBus: codeagentbus.NoopPublisher{},
	}
}

func (r *Runner) Run(ctx context.Context) error {
	if err := r.initAgentBus(); err != nil {
		return err
	}
	if err := r.initTransport(ctx); err != nil {
		_ = r.agentBus.Close()
		return err
	}
	defer r.closeResources()

	nodeID, agentToken, err := r.register(ctx)
	if err != nil {
		return fmt.Errorf("register agent: %w", err)
	}
	log.Printf("edge-agent registered node_id=%s name=%s", nodeID, r.agentName())

	heartbeatTicker := time.NewTicker(r.cfg.HeartbeatEvery)
	defer heartbeatTicker.Stop()
	pollTicker := time.NewTicker(r.cfg.PollEvery)
	defer pollTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("edge-agent shutting down")
			return nil
		case <-heartbeatTicker.C:
			if err := r.sendHeartbeat(ctx, nodeID, agentToken); err != nil {
				log.Printf("heartbeat error: %v", err)
			}
		case <-pollTicker.C:
			if err := r.claimAndExecute(ctx, nodeID, agentToken); err != nil {
				log.Printf("claim/execute error: %v", err)
			}
		}
	}
}

func (r *Runner) register(ctx context.Context) (string, string, error) {
	if r.cfg.Transport == "grpc" {
		resp, err := r.grpcClient.RegisterAgent(ctx, &agentpb.RegisterAgentRequest{
			BootstrapToken: r.cfg.BootstrapToken,
			Name:           r.agentName(),
			Region:         r.cfg.Region,
			Tags:           parseTags(r.cfg.Tags),
			CpuTotal:       int32(r.cfg.CPUQuota),
			MemoryTotalMb:  int32(r.cfg.MemoryQuotaMB),
			SecurityLevel:  r.cfg.SecurityLevel,
		})
		if err != nil {
			return "", "", err
		}
		return resp.GetNodeId(), resp.GetAgentToken(), nil
	}
	body := map[string]interface{}{
		"bootstrap_token": r.cfg.BootstrapToken,
		"name":            r.agentName(),
		"region":          r.cfg.Region,
		"cpu_total":       r.cfg.CPUQuota,
		"memory_total_mb": r.cfg.MemoryQuotaMB,
		"security_level":  r.cfg.SecurityLevel,
		"tags":            parseTags(r.cfg.Tags),
	}
	var resp registerResponse
	if err := doJSON(ctx, r.client, http.MethodPost, r.cfg.BaseURL+"/api/v1/agent/register", nil, body, &resp); err != nil {
		return "", "", err
	}
	if resp.Code != "ok" {
		return "", "", fmt.Errorf("register failed: %s", resp.Message)
	}
	return resp.Data.Node.ID, resp.Data.AgentToken, nil
}

func (r *Runner) sendHeartbeat(ctx context.Context, nodeID, agentToken string) error {
	if r.cfg.Transport == "grpc" {
		resp, err := r.grpcClient.Heartbeat(ctx, &agentpb.HeartbeatRequest{
			NodeId:       nodeID,
			AgentToken:   agentToken,
			CpuUsed:      0,
			MemoryUsedMb: 0,
		})
		if err != nil {
			return err
		}
		if resp.GetStatus() == "" {
			return fmt.Errorf("empty heartbeat status")
		}
		return nil
	}
	headers := map[string]string{
		"X-Agent-Node-ID": nodeID,
		"X-Agent-Token":   agentToken,
	}
	var resp struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := doJSON(ctx, r.client, http.MethodPost, r.cfg.BaseURL+"/api/v1/agent/heartbeat", headers, map[string]int{
		"cpu_used":       0,
		"memory_used_mb": 0,
	}, &resp); err != nil {
		return err
	}
	if resp.Code != "ok" {
		return fmt.Errorf("heartbeat failed: %s", resp.Message)
	}
	return nil
}

func (r *Runner) claimAndExecute(ctx context.Context, nodeID, agentToken string) error {
	if r.cfg.Transport == "grpc" {
		resp, err := r.grpcClient.ClaimTask(ctx, &agentpb.ClaimTaskRequest{
			NodeId:     nodeID,
			AgentToken: agentToken,
		})
		if err != nil {
			return err
		}
		if !resp.GetAvailable() {
			return nil
		}
		task := core.Task{
			ID: resp.GetTaskId(),
			TaskSpec: core.TaskSpec{
				Runtime: core.RuntimeSpec{
					Type:    resp.GetRuntimeType(),
					Command: resp.GetCommand(),
				},
			},
		}
		run := core.TaskRun{ID: resp.GetRunId()}
		log.Printf("claimed task task_id=%s run_id=%s", task.ID, run.ID)
		result, logs, errMessage, status := r.executeTask(ctx, task)
		return r.reportCompletionGRPCWithRetry(ctx, nodeID, agentToken, task.ID, run.ID, status, result, errMessage, logs)
	}
	headers := map[string]string{
		"X-Agent-Node-ID": nodeID,
		"X-Agent-Token":   agentToken,
	}
	var claim claimResponse
	if err := doJSON(ctx, r.client, http.MethodPost, r.cfg.BaseURL+"/api/v1/agent/tasks/claim", headers, map[string]string{}, &claim); err != nil {
		return err
	}
	if claim.Code != "ok" {
		return fmt.Errorf("claim failed: %s", claim.Message)
	}
	if !claim.Data.Available {
		return nil
	}

	log.Printf("claimed task task_id=%s run_id=%s", claim.Data.Task.ID, claim.Data.Run.ID)
	result, logs, errMessage, status := r.executeTask(ctx, claim.Data.Task)
	completeBody := map[string]interface{}{
		"run_id":        claim.Data.Run.ID,
		"status":        status,
		"result":        result,
		"error_message": errMessage,
		"logs":          logs,
	}
	return r.reportCompletionWithRetry(ctx, claim.Data.Task.ID, headers, completeBody)
}

func (r *Runner) executeTask(ctx context.Context, task core.Task) (string, []string, string, string) {
	if task.TaskSpec.TaskType == "coding_agent_job" {
		return codeagent.Run(ctx, r.cfg, task, r.agentBus)
	}
	if task.TaskSpec.Runtime.Type != "shell" {
		return "", []string{"unsupported runtime type: " + task.TaskSpec.Runtime.Type}, "unsupported runtime type", core.TaskStatusFailed
	}

	commandCtx, cancel := context.WithTimeout(ctx, r.cfg.CommandTimeout)
	defer cancel()

	cmd := exec.CommandContext(commandCtx, "bash", "-lc", task.TaskSpec.Runtime.Command)
	output, err := cmd.CombinedOutput()
	logLines := outputToLines(output)
	if len(logLines) == 0 {
		logLines = []string{"command produced no output"}
	}

	if err != nil {
		errMessage := err.Error()
		if commandCtx.Err() == context.DeadlineExceeded {
			errMessage = "command timeout"
		}
		return "", logLines, errMessage, core.TaskStatusFailed
	}
	if result := strings.TrimSpace(string(output)); result != "" {
		return result, logLines, "", core.TaskStatusSucceeded
	}
	return fmt.Sprintf("command completed on agent %s", r.agentName()), logLines, "", core.TaskStatusSucceeded
}

func (r *Runner) agentName() string {
	if name := strings.TrimSpace(r.cfg.Name); name != "" {
		return name
	}
	if hostname, err := os.Hostname(); err == nil && strings.TrimSpace(hostname) != "" {
		return hostname
	}
	return "edge-agent"
}

func outputToLines(output []byte) []string {
	text := strings.TrimSpace(string(output))
	if text == "" {
		return nil
	}
	parts := strings.Split(text, "\n")
	lines := make([]string, 0, len(parts))
	for _, line := range parts {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func parseTags(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	result := make(map[string]string)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if key != "" {
			result[key] = value
		}
	}
	return result
}

func doJSON(ctx context.Context, client *http.Client, method, url string, headers map[string]string, reqBody, respBody interface{}) error {
	var bodyBytes []byte
	if reqBody != nil {
		var err error
		bodyBytes, err = json.Marshal(reqBody)
		if err != nil {
			return err
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		var failure struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&failure)
		if failure.Message == "" {
			failure.Message = resp.Status
		}
		return fmt.Errorf("http %d: %s", resp.StatusCode, failure.Message)
	}
	if respBody != nil {
		return json.NewDecoder(resp.Body).Decode(respBody)
	}
	return nil
}

func (r *Runner) reportCompletionWithRetry(ctx context.Context, taskID string, headers map[string]string, body map[string]interface{}) error {
	var lastErr error
	for attempt := 0; attempt < 10; attempt++ {
		var completeResp struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		err := doJSON(ctx, r.client, http.MethodPost, r.cfg.BaseURL+"/api/v1/agent/tasks/"+taskID+"/complete", headers, body, &completeResp)
		if err == nil && completeResp.Code == "ok" {
			return nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("complete failed: %s", completeResp.Message)
		}
		delay := time.Duration(attempt+1) * 500 * time.Millisecond
		select {
		case <-ctx.Done():
			return lastErr
		case <-time.After(delay):
		}
	}
	return lastErr
}

func (r *Runner) reportCompletionGRPCWithRetry(ctx context.Context, nodeID, agentToken, taskID, runID, statusValue, result, errMessage string, logs []string) error {
	var lastErr error
	for attempt := 0; attempt < 10; attempt++ {
		_, err := r.grpcClient.CompleteTask(ctx, &agentpb.CompleteTaskRequest{
			NodeId:       nodeID,
			AgentToken:   agentToken,
			TaskId:       taskID,
			RunId:        runID,
			Status:       statusValue,
			Result:       result,
			ErrorMessage: errMessage,
			Logs:         logs,
		})
		if err == nil {
			return nil
		}
		lastErr = err
		delay := time.Duration(attempt+1) * 500 * time.Millisecond
		select {
		case <-ctx.Done():
			return lastErr
		case <-time.After(delay):
		}
	}
	return lastErr
}

func (r *Runner) initTransport(ctx context.Context) error {
	if r.cfg.Transport != "grpc" {
		return nil
	}
	var opts []grpc.DialOption
	if r.cfg.TLSEnabled {
		tlsCfg, err := tlsconfig.NewClientConfig(r.cfg.TLSCAFile, r.cfg.TLSCertFile, r.cfg.TLSKeyFile, r.cfg.TLSServerName)
		if err != nil {
			return err
		}
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}
	conn, err := grpc.DialContext(ctx, r.cfg.GRPCAddr, opts...)
	if err != nil {
		return err
	}
	r.grpcConn = conn
	r.grpcClient = agentpb.NewAgentGatewayClient(conn)
	return nil
}

func (r *Runner) closeResources() {
	if r.grpcConn != nil {
		_ = r.grpcConn.Close()
	}
	if r.agentBus != nil {
		_ = r.agentBus.Close()
	}
}

func (r *Runner) initAgentBus() error {
	if r.cfg.AgentBusBackend != "rocketmq" {
		return nil
	}
	busCfg := config.Config{
		RocketMQNameServers:   r.cfg.RocketMQNameServers,
		RocketMQTopic:         r.cfg.RocketMQTopic,
		RocketMQProducerGroup: r.cfg.RocketMQProducerGroup,
	}
	bus, err := rocketmqbus.NewAgentBus(busCfg, r.cfg.RocketMQProducerGroup)
	if err != nil {
		return err
	}
	r.agentBus = bus
	return nil
}
