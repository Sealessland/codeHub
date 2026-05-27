import { useEffect, useMemo, useState } from 'react';
import { usePoll } from '../hooks/usePoll';
import { healthCheck, listWorkspaces, listNodes, listTasks } from '../api/client';
import { StatusBadge } from '../components/StatusBadge';
import { Spinner } from '../components/Spinner';
import { EmptyState } from '../components/EmptyState';
import { ErrorState } from '../components/ErrorState';

function useCounts() {
  const ws = usePoll(listWorkspaces, 8000, { enabled: true });
  const nodes = usePoll(listNodes, 8000, { enabled: true });
  const tasks = usePoll(listTasks, 8000, { enabled: true });
  return { ws, nodes, tasks };
}

function Tile({ title, value, sub, kind = 'default' }) {
  return (
    <div className={`tile tile-${kind}`}>
      <div className="tile-title">{title}</div>
      <div className="tile-value">{value}</div>
      {sub ? <div className="tile-sub">{sub}</div> : null}
    </div>
  );
}

function ResourceBar({ label, used, total, unit }) {
  const pct = total > 0 ? Math.round((used / total) * 100) : 0;
  return (
    <div className="resource-bar">
      <div className="resource-bar-header">
        <span className="resource-bar-label">{label}</span>
        <span className="resource-bar-pct">{pct}%</span>
      </div>
      <div className="resource-bar-track">
        <div
          className="resource-bar-fill"
          style={{ width: `${pct}%` }}
          data-pct={pct}
        />
      </div>
      <div className="resource-bar-footer">
        {used} / {total} {unit}
      </div>
    </div>
  );
}

export function CommandCenter({ workspaceID }) {
  const health = usePoll(healthCheck, 10000, { enabled: true });
  const { ws, nodes, tasks } = useCounts();

  const nodeStats = useMemo(() => {
    const arr = nodes.value?.data || [];
    const online = arr.filter((n) => String(n.status).toLowerCase() === 'online').length;
    const totalCPU = arr.reduce((s, n) => s + (n.cpu_total || 0), 0);
    const usedCPU = arr.reduce((s, n) => s + (n.cpu_used || 0), 0);
    const totalMem = arr.reduce((s, n) => s + (n.memory_total_mb || 0), 0);
    const usedMem = arr.reduce((s, n) => s + (n.memory_used_mb || 0), 0);
    return { count: arr.length, online, totalCPU, usedCPU, totalMem, usedMem };
  }, [nodes.value]);

  const taskStats = useMemo(() => {
    const arr = tasks.value?.data || [];
    const byStatus = {};
    arr.forEach((t) => {
      const s = String(t.status || 'unknown').toLowerCase();
      byStatus[s] = (byStatus[s] || 0) + 1;
    });
    return { count: arr.length, byStatus };
  }, [tasks.value]);

  const filteredTasks = useMemo(() => {
    const arr = tasks.value?.data || [];
    if (!workspaceID) return arr.slice(0, 8);
    return arr.filter((t) => String(t.workspace_id) === String(workspaceID)).slice(0, 8);
  }, [tasks.value, workspaceID]);

  return (
    <div className="view command-center">
      <div className="section-header">
        <h2>Command Center</h2>
        <div className="section-actions">
          <button className="btn btn-sm" onClick={() => { health.refresh(); ws.refresh(); nodes.refresh(); tasks.refresh(); }}>
            Refresh
          </button>
        </div>
      </div>

      <div className="tiles">
        <Tile
          title="Health"
          value={health.status === 'loading' ? <Spinner size={16} /> : health.error ? 'Error' : 'Healthy'}
          sub={health.value?.data?.service || health.value?.data?.phase || ''}
          kind={health.error ? 'err' : 'ok'}
        />
        <Tile title="Workspaces" value={ws.value?.data?.length ?? 0} sub="total" />
        <Tile title="Nodes" value={nodeStats.count} sub={`${nodeStats.online} online`} />
        <Tile title="Tasks" value={taskStats.count} sub="total" />
      </div>

      <div className="tiles">
        <Tile
          title="CPU"
          value={`${nodeStats.usedCPU} / ${nodeStats.totalCPU}`}
          sub="cores"
          kind={nodeStats.totalCPU > 0 && nodeStats.usedCPU / nodeStats.totalCPU > 0.8 ? 'warn' : 'default'}
        />
        <Tile
          title="Memory"
          value={`${nodeStats.usedMem} / ${nodeStats.totalMem}`}
          sub="MB"
          kind={nodeStats.totalMem > 0 && nodeStats.usedMem / nodeStats.totalMem > 0.8 ? 'warn' : 'default'}
        />
      </div>

      <div className="panel">
        <div className="panel-header">
          <h3>Cluster Capacity</h3>
        </div>
        {nodes.status === 'loading' && !nodes.value ? (
          <div className="state loading"><Spinner size={16} /><span>Loading nodes…</span></div>
        ) : nodes.error ? (
          <ErrorState error={nodes.error} onRetry={nodes.refresh} />
        ) : nodeStats.count === 0 ? (
          <EmptyState title="No nodes" message="Register nodes to see capacity." />
        ) : (
          <div className="resource-bars">
            <ResourceBar label="CPU Cores" used={nodeStats.usedCPU} total={nodeStats.totalCPU} unit="cores" />
            <ResourceBar label="Memory" used={nodeStats.usedMem} total={nodeStats.totalMem} unit="MB" />
          </div>
        )}
      </div>

      <div className="panel">
        <div className="panel-header">
          <h3>Recent Tasks</h3>
          {workspaceID ? <span className="hint">filtered by workspace</span> : null}
        </div>
        {tasks.status === 'loading' && !tasks.value ? (
          <div className="state loading"><Spinner size={16} /><span>Loading tasks…</span></div>
        ) : tasks.error ? (
          <ErrorState error={tasks.error} onRetry={tasks.refresh} />
        ) : filteredTasks.length === 0 ? (
          <EmptyState title="No tasks" message="Create tasks to see them here." />
        ) : (
          <div className="table-wrap">
            <table className="data-table compact">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Name</th>
                  <th>Policy</th>
                  <th>Priority</th>
                  <th>Status</th>
                  <th>Node</th>
                </tr>
              </thead>
              <tbody>
                {filteredTasks.map((t) => (
                  <tr key={t.id}>
                    <td className="mono">{t.id}</td>
                    <td>{t.task_name}</td>
                    <td>{t.target_policy}</td>
                    <td>{t.priority}</td>
                    <td><StatusBadge status={t.status} /></td>
                    <td className="mono">{t.assigned_node || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="panel">
        <div className="panel-header"><h3>Scheduling Flow</h3></div>
        <div className="flow">
          <div className="flow-step">
            <div className="flow-step-title">1. Submit</div>
            <div className="flow-step-desc">Task created with policy and tags.</div>
          </div>
          <div className="flow-arrow">→</div>
          <div className="flow-step">
            <div className="flow-step-title">2. Match</div>
            <div className="flow-step-desc">Scheduler matches nodes by policy, security, and capacity.</div>
          </div>
          <div className="flow-arrow">→</div>
          <div className="flow-step">
            <div className="flow-step-title">3. Assign</div>
            <div className="flow-step-desc">Node assigned; task moves to running.</div>
          </div>
          <div className="flow-arrow">→</div>
          <div className="flow-step">
            <div className="flow-step-title">4. Complete</div>
            <div className="flow-step-desc">Result collected; logs available.</div>
          </div>
        </div>
      </div>
    </div>
  );
}
