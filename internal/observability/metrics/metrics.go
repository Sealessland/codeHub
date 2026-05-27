package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
)

type counter struct {
	name string
	help string
	mu   sync.Mutex
	vals map[string]uint64
}

func newCounter(name, help string) *counter {
	return &counter{name: name, help: help, vals: make(map[string]uint64)}
}

func (c *counter) inc(labels map[string]string) {
	key := labelKey(labels)
	c.mu.Lock()
	c.vals[key]++
	c.mu.Unlock()
}

func (c *counter) writeTo(b *strings.Builder) {
	b.WriteString("# HELP " + c.name + " " + c.help + "\n")
	b.WriteString("# TYPE " + c.name + " counter\n")
	c.mu.Lock()
	defer c.mu.Unlock()
	keys := make([]string, 0, len(c.vals))
	for key := range c.vals {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		b.WriteString(fmt.Sprintf("%s%s %d\n", c.name, key, c.vals[key]))
	}
}

var (
	tasksCreated      = newCounter("codeagenthub_tasks_created_total", "Total number of created coding tasks")
	tasksCanceled     = newCounter("codeagenthub_tasks_canceled_total", "Total number of canceled coding tasks")
	agentHeartbeats   = newCounter("codeagenthub_agent_heartbeats_total", "Total number of agent heartbeats")
	agentClaims       = newCounter("codeagenthub_agent_claims_total", "Total number of task claims by agents")
	agentCompletions  = newCounter("codeagenthub_agent_completions_total", "Total number of agent task completions")
	schedulerRetries  = newCounter("codeagenthub_scheduler_retries_total", "Total number of scheduler retries")
	schedulerWaiting  = newCounter("codeagenthub_scheduler_waiting_total", "Total number of waiting_resource transitions")
	outboxDispatches  = newCounter("codeagenthub_outbox_dispatch_total", "Total number of outbox events dispatched")
	agentBusPublishes = newCounter("codeagenthub_agent_bus_publish_total", "Total number of RocketMQ collaboration events")
)

func IncTaskCreated(taskType string)   { tasksCreated.inc(map[string]string{"task_type": taskType}) }
func IncTaskCanceled(taskType string)  { tasksCanceled.inc(map[string]string{"task_type": taskType}) }
func IncAgentHeartbeat()               { agentHeartbeats.inc(nil) }
func IncAgentClaim(taskType string)    { agentClaims.inc(map[string]string{"task_type": taskType}) }
func IncAgentCompletion(status string) { agentCompletions.inc(map[string]string{"status": status}) }
func IncSchedulerRetry(taskType string) {
	schedulerRetries.inc(map[string]string{"task_type": taskType})
}
func IncSchedulerWaiting(taskType string) {
	schedulerWaiting.inc(map[string]string{"task_type": taskType})
}
func IncOutboxDispatch(eventType string) {
	outboxDispatches.inc(map[string]string{"event_type": eventType})
}
func IncAgentBusPublish(role, eventType string) {
	agentBusPublishes.inc(map[string]string{"role": role, "event_type": eventType})
}

func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		var b strings.Builder
		for _, c := range []*counter{
			tasksCreated,
			tasksCanceled,
			agentHeartbeats,
			agentClaims,
			agentCompletions,
			schedulerRetries,
			schedulerWaiting,
			outboxDispatches,
			agentBusPublishes,
		} {
			c.writeTo(&b)
		}
		_, _ = w.Write([]byte(b.String()))
	})
}

func labelKey(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("{")
	for i, key := range keys {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(fmt.Sprintf(`%s="%s"`, key, labels[key]))
	}
	b.WriteString("}")
	return b.String()
}
