import { useState, useEffect, useRef, useCallback } from 'react';
import { usePoll } from '../hooks/usePoll';
import { listTasks, getTask, getTaskLogs, listNodes, heartbeatNode } from '../api/client';
import { StatusBadge } from '../components/StatusBadge';
import { Spinner } from '../components/Spinner';
import { EmptyState } from '../components/EmptyState';
import { ErrorState } from '../components/ErrorState';

function formatTime(iso) {
  if (!iso) return '—';
  try {
    const d = new Date(iso);
    return d.toLocaleTimeString() + '.' + String(d.getMilliseconds()).padStart(3, '0');
  } catch {
    return iso;
  }
}

function TimelineItem({ time, title, detail, kind = 'neutral' }) {
  return (
    <div className={`timeline-item timeline-${kind}`}>
      <div className="timeline-time">{time}</div>
      <div className="timeline-body">
        <div className="timeline-title">{title}</div>
        {detail ? <div className="timeline-detail">{detail}</div> : null}
      </div>
    </div>
  );
}

export function LiveMonitor({ workspaceID }) {
  const [selectedTaskID, setSelectedTaskID] = useState(null);
  const [pollInterval, setPollInterval] = useState(5000);
  const [autoScroll, setAutoScroll] = useState(true);
  const logsEndRef = useRef(null);

  const tasksPoll = usePoll(() => listTasks(workspaceID), pollInterval, { enabled: true });
  const nodesPoll = usePoll(listNodes, pollInterval, { enabled: true });

  const taskDetailReq = usePoll(() => getTask(selectedTaskID), pollInterval, { enabled: !!selectedTaskID });
  const taskLogsReq = usePoll(() => getTaskLogs(selectedTaskID), pollInterval, { enabled: !!selectedTaskID });

  const logs = taskLogsReq.value?.data || [];
  const logContent = logs.map((l) => l.log_content).join('\n');

  useEffect(() => {
    if (autoScroll && logsEndRef.current) {
      logsEndRef.current.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [logContent, autoScroll]);

  const tasks = tasksPoll.value?.data || [];
  const nodes = nodesPoll.value?.data || [];

  const events = useCallback(() => {
    const ev = [];
    tasks.forEach((t) => {
      ev.push({
        time: formatTime(t.created_at),
        title: `Task ${t.task_name}`,
        detail: `Status: ${t.status} • Policy: ${t.target_policy} • Node: ${t.assigned_node || '—'}`,
        kind: String(t.status).toLowerCase() === 'running' ? 'ok' : String(t.status).toLowerCase() === 'failed' ? 'err' : 'neutral',
      });
    });
    nodes.forEach((n) => {
      ev.push({
        time: formatTime(n.last_heartbeat),
        title: `Node ${n.name}`,
        detail: `Type: ${n.node_type} • Region: ${n.region} • Status: ${n.status}`,
        kind: String(n.status).toLowerCase() === 'online' ? 'ok' : 'warn',
      });
    });
    ev.sort((a, b) => b.time.localeCompare(a.time));
    return ev.slice(0, 40);
  }, [tasks, nodes])();

  return (
    <div className="view live-monitor">
      <div className="section-header">
        <h2>Live Monitor</h2>
        <div className="section-actions">
          <label className="hint" style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <input
              type="checkbox"
              checked={autoScroll}
              onChange={(e) => setAutoScroll(e.target.checked)}
            />
            Auto-scroll
          </label>
          <select
            className="input input-sm"
            value={pollInterval}
            onChange={(e) => setPollInterval(Number(e.target.value))}
          >
            <option value={2000}>2s</option>
            <option value={5000}>5s</option>
            <option value={10000}>10s</option>
            <option value={30000}>30s</option>
          </select>
          <button className="btn btn-sm" onClick={() => { tasksPoll.refresh(); nodesPoll.refresh(); }}>
            Refresh
          </button>
        </div>
      </div>

      <div className="monitor-grid">
        <div className="monitor-col">
          <div className="panel">
            <div className="panel-header"><h3>Event Rail</h3></div>
            {tasksPoll.status === 'loading' && !tasksPoll.value ? (
              <div className="state loading"><Spinner size={16} /><span>Loading…</span></div>
            ) : tasksPoll.error ? (
              <ErrorState error={tasksPoll.error} onRetry={tasksPoll.refresh} />
            ) : events.length === 0 ? (
              <EmptyState title="No events" message="Tasks and heartbeats will appear here." />
            ) : (
              <div className="timeline">
                {events.map((ev, idx) => (
                  <TimelineItem key={idx} {...ev} />
                ))}
              </div>
            )}
          </div>
        </div>

        <div className="monitor-col">
          <div className="panel">
            <div className="panel-header"><h3>Tasks</h3></div>
            {tasksPoll.status === 'loading' && !tasksPoll.value ? (
              <div className="state loading"><Spinner size={16} /><span>Loading…</span></div>
            ) : tasks.length === 0 ? (
              <EmptyState title="No tasks" message="Create tasks to monitor them." />
            ) : (
              <div className="task-list">
                {tasks.map((t) => (
                  <button
                    key={t.id}
                    className={`task-row ${selectedTaskID === t.id ? 'active' : ''}`}
                    onClick={() => setSelectedTaskID(t.id)}
                  >
                    <div className="task-row-top">
                      <span className="task-row-name">{t.task_name}</span>
                      <StatusBadge status={t.status} />
                    </div>
                    <div className="task-row-meta">
                      {t.target_policy} • P{t.priority} • {t.assigned_node || 'unassigned'}
                    </div>
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>

        <div className="monitor-col monitor-wide">
          <div className="panel">
            <div className="panel-header">
              <h3>Task Detail & Logs</h3>
              {selectedTaskID ? (
                <span className="hint mono">{selectedTaskID}</span>
              ) : null}
            </div>
            {!selectedTaskID ? (
              <EmptyState title="No task selected" message="Select a task to view details and logs." />
            ) : taskDetailReq.status === 'loading' && !taskDetailReq.value ? (
              <div className="state loading"><Spinner size={16} /><span>Loading detail…</span></div>
            ) : taskDetailReq.error ? (
              <ErrorState error={taskDetailReq.error} onRetry={taskDetailReq.refresh} />
            ) : (
              <div className="task-detail">
                <div className="detail-grid">
                  <div className="detail-item"><span className="detail-label">Name</span><span className="detail-value">{taskDetailReq.value?.data?.task_name}</span></div>
                  <div className="detail-item"><span className="detail-label">Status</span><span className="detail-value"><StatusBadge status={taskDetailReq.value?.data?.status} /></span></div>
                  <div className="detail-item"><span className="detail-label">Policy</span><span className="detail-value">{taskDetailReq.value?.data?.target_policy}</span></div>
                  <div className="detail-item"><span className="detail-label">Priority</span><span className="detail-value">{taskDetailReq.value?.data?.priority}</span></div>
                  <div className="detail-item"><span className="detail-label">Node</span><span className="detail-value mono">{taskDetailReq.value?.data?.assigned_node || '—'}</span></div>
                  <div className="detail-item"><span className="detail-label">Created</span><span className="detail-value">{formatTime(taskDetailReq.value?.data?.created_at)}</span></div>
                </div>
                <div className="log-panel">
                  <div className="log-header">Logs</div>
                  <pre className="log-body">
                    {logContent || 'No logs yet.'}
                    <div ref={logsEndRef} />
                  </pre>
                </div>
              </div>
            )}
          </div>
        </div>
      </div>

      <div className="panel">
        <div className="panel-header"><h3>Node Heartbeats</h3></div>
        {nodesPoll.status === 'loading' && !nodesPoll.value ? (
          <div className="state loading"><Spinner size={16} /><span>Loading nodes…</span></div>
        ) : nodesPoll.error ? (
          <ErrorState error={nodesPoll.error} onRetry={nodesPoll.refresh} />
        ) : nodes.length === 0 ? (
          <EmptyState title="No nodes" message="Register nodes to see heartbeats." />
        ) : (
          <div className="node-cards">
            {nodes.map((n) => {
              const cpuPct = n.cpu_total > 0 ? Math.round(((n.cpu_used || 0) / n.cpu_total) * 100) : 0;
              const memPct = n.memory_total_mb > 0 ? Math.round(((n.memory_used_mb || 0) / n.memory_total_mb) * 100) : 0;
              return (
                <div className="node-card" key={n.id}>
                  <div className="node-card-header">
                    <span className="node-card-name">{n.name}</span>
                    <StatusBadge status={n.status} />
                  </div>
                  <div className="node-card-meta">{n.node_type} • {n.region}</div>
                  <div className="node-card-bars">
                    <div className="resource-bar">
                      <div className="resource-bar-header">
                        <span className="resource-bar-label">CPU</span>
                        <span className="resource-bar-pct">{cpuPct}%</span>
                      </div>
                      <div className="resource-bar-track">
                        <div className="resource-bar-fill" style={{ width: `${cpuPct}%` }} data-pct={cpuPct} />
                      </div>
                    </div>
                    <div className="resource-bar">
                      <div className="resource-bar-header">
                        <span className="resource-bar-label">Mem</span>
                        <span className="resource-bar-pct">{memPct}%</span>
                      </div>
                      <div className="resource-bar-track">
                        <div className="resource-bar-fill" style={{ width: `${memPct}%` }} data-pct={memPct} />
                      </div>
                    </div>
                  </div>
                  <div className="node-card-footer">
                    <span className="mono">HB: {formatTime(n.last_heartbeat)}</span>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
