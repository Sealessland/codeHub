import { useState, useCallback, useEffect } from 'react';
import { useAsync } from '../hooks/useAsync';
import {
  setApiBase,
  getApiBase,
  registerUser,
  loginUser,
  setToken,
  setStoredUser,
  getStoredUser,
  listWorkspaces,
  createWorkspace,
  listNodes,
  registerNode,
  listTasks,
  createTask,
  cancelTask,
} from '../api/client';
import { StatusBadge } from '../components/StatusBadge';
import { Spinner } from '../components/Spinner';
import { EmptyState } from '../components/EmptyState';
import { ErrorState } from '../components/ErrorState';

function Section({ title, children, actions }) {
  return (
    <div className="panel">
      <div className="panel-header">
        <h3>{title}</h3>
        {actions ? <div className="section-actions">{actions}</div> : null}
      </div>
      {children}
    </div>
  );
}

function InlineForm({ fields, onSubmit, submitLabel, loading, error }) {
  const [data, setData] = useState(() => {
    const init = {};
    fields.forEach((f) => (init[f.name] = f.default || ''));
    return init;
  });

  const update = (name, value) => setData((d) => ({ ...d, [name]: value }));

  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(data);
      }}
    >
      <div className="form-grid">
        {fields.map((f) => (
          <div className="form-field" key={f.name}>
            <label className="label">{f.label}</label>
            {f.type === 'select' ? (
              <select
                className="input"
                value={data[f.name]}
                onChange={(e) => update(f.name, e.target.value)}
              >
                {f.options.map((o) => (
                  <option key={o.value} value={o.value}>{o.label}</option>
                ))}
              </select>
            ) : f.type === 'textarea' ? (
              <textarea
                className="input"
                rows={3}
                value={data[f.name]}
                onChange={(e) => update(f.name, e.target.value)}
                placeholder={f.placeholder || ''}
              />
            ) : (
              <input
                className="input"
                type={f.type || 'text'}
                value={data[f.name]}
                onChange={(e) => update(f.name, e.target.value)}
                placeholder={f.placeholder || ''}
              />
            )}
          </div>
        ))}
      </div>
      <div className="form-actions">
        <button className="btn" type="submit" disabled={loading}>
          {loading ? <Spinner size={14} /> : submitLabel}
        </button>
        {error ? <span className="err-msg">{error.message || String(error)}</span> : null}
      </div>
    </form>
  );
}

function DataTable({ columns, rows, keyExtractor, emptyTitle, emptyMessage }) {
  if (!rows || rows.length === 0) {
    return <EmptyState title={emptyTitle} message={emptyMessage} />;
  }
  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c.key} style={c.width ? { width: c.width } : {}}>{c.title}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, idx) => (
            <tr key={keyExtractor ? keyExtractor(r) : idx}>
              {columns.map((c) => (
                <td key={c.key}>{c.render ? c.render(r) : r[c.key]}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function OpsConsole({ token, user, onAuthChange, workspaceID, onWorkspaceChange }) {
  const [apiUrl, setApiUrl] = useState(() => getApiBase());
  const [authTab, setAuthTab] = useState('login');

  const loginReq = useAsync(loginUser);
  const registerReq = useAsync(registerUser);

  const wsList = useAsync(listWorkspaces, { immediate: true });
  const wsCreate = useAsync(createWorkspace);

  const nodeList = useAsync(listNodes, { immediate: true });
  const nodeCreate = useAsync(registerNode);

  const taskList = useAsync(listTasks, { immediate: true });
  const taskCreate = useAsync(createTask);
  const taskCancel = useAsync(cancelTask);

  const refreshAll = useCallback(() => {
    wsList.execute();
    nodeList.execute();
    taskList.execute(workspaceID);
  }, [wsList, nodeList, taskList, workspaceID]);

  useEffect(() => {
    taskList.execute(workspaceID);
  }, [workspaceID]);

  const handleLogin = async (data) => {
    try {
      const res = await loginReq.execute(data.username, data.password);
      const t = res?.data?.token;
      const u = res?.data?.user;
      if (t) setToken(t);
      if (u) setStoredUser(u);
      onAuthChange(t, u);
      wsList.execute();
      nodeList.execute();
      taskList.execute(workspaceID);
    } catch {}
  };

  const handleRegister = async (data) => {
    try {
      const res = await registerReq.execute(data.username, data.password);
      const t = res?.data?.token;
      const u = res?.data?.user;
      if (t) setToken(t);
      if (u) setStoredUser(u);
      onAuthChange(t, u);
      wsList.execute();
      nodeList.execute();
      taskList.execute(workspaceID);
    } catch {}
  };

  const handleCreateWorkspace = async (data) => {
    try {
      await wsCreate.execute(data);
      wsList.execute();
    } catch {}
  };

  const handleRegisterNode = async (data) => {
    const payload = {
      name: data.name,
      node_type: data.node_type,
      region: data.region,
      cpu_total: Number(data.cpu_total) || 0,
      memory_total_mb: Number(data.memory_total_mb) || 0,
      security_level: Number(data.security_level) || 0,
      tags: data.tags ? data.tags.split(',').map((s) => s.trim()).filter(Boolean) : [],
    };
    try {
      await nodeCreate.execute(payload);
      nodeList.execute();
    } catch {}
  };

  const handleCreateTask = async (data) => {
    const payload = {
      workspace_id: workspaceID || data.workspace_id,
      name: data.name,
      target_policy: data.target_policy,
      priority: Number(data.priority) || 0,
      security_level: Number(data.security_level) || 0,
      required_tags: data.required_tags ? data.required_tags.split(',').map((s) => s.trim()).filter(Boolean) : [],
      resource: {
        cpu: Number(data.cpu) || 0,
        memory_mb: Number(data.memory_mb) || 0,
      },
      runtime: {
        type: data.runtime_type,
        image: data.runtime_image || undefined,
        command: data.runtime_command || undefined,
      },
    };
    try {
      await taskCreate.execute(payload);
      taskList.execute(workspaceID);
    } catch {}
  };

  const handleCancel = async (taskID) => {
    try {
      await taskCancel.execute(taskID);
      taskList.execute(workspaceID);
    } catch {}
  };

  const workspaces = wsList.value?.data || [];
  const nodes = nodeList.value?.data || [];
  const tasks = taskList.value?.data || [];

  return (
    <div className="view ops-console">
      <div className="section-header">
        <h2>Ops Console</h2>
        <div className="section-actions">
          <button className="btn btn-sm" onClick={refreshAll}>Refresh</button>
        </div>
      </div>

      <Section title="API & Auth">
        <div className="form-field">
          <label className="label">API Base URL</label>
          <input
            className="input"
            type="url"
            placeholder={window.location.origin}
            value={apiUrl}
            onChange={(e) => {
              setApiUrl(e.target.value);
              setApiBase(e.target.value);
            }}
          />
          <p className="hint">Leave blank for same-origin.</p>
        </div>

        <div className="auth-status">
          <span className="label">Token:</span>
          <span className="mono">{token ? `${token.slice(0, 12)}…` : 'none'}</span>
          {token ? (
            <button
              className="btn btn-sm btn-ghost"
              onClick={() => {
                setToken('');
                setStoredUser(null);
                onAuthChange(null, null);
              }}
            >
              Log out
            </button>
          ) : null}
        </div>

        {!token ? (
          <div className="auth-form">
            <div className="segmented">
              <button
                className={`segment ${authTab === 'login' ? 'active' : ''}`}
                onClick={() => setAuthTab('login')}
              >
                Login
              </button>
              <button
                className={`segment ${authTab === 'register' ? 'active' : ''}`}
                onClick={() => setAuthTab('register')}
              >
                Register
              </button>
            </div>
            {authTab === 'login' ? (
              <InlineForm
                fields={[
                  { name: 'username', label: 'Username', placeholder: 'operator' },
                  { name: 'password', label: 'Password', type: 'password', placeholder: '••••••' },
                ]}
                onSubmit={handleLogin}
                submitLabel="Login"
                loading={loginReq.status === 'loading'}
                error={loginReq.error}
              />
            ) : (
              <InlineForm
                fields={[
                  { name: 'username', label: 'Username', placeholder: 'operator' },
                  { name: 'password', label: 'Password', type: 'password', placeholder: '••••••' },
                ]}
                onSubmit={handleRegister}
                submitLabel="Register"
                loading={registerReq.status === 'loading'}
                error={registerReq.error}
              />
            )}
          </div>
        ) : null}
      </Section>

      <Section
        title="Workspaces"
        actions={
          <select
            className="input input-sm"
            value={workspaceID || ''}
            onChange={(e) => onWorkspaceChange(e.target.value || null)}
          >
            <option value="">All workspaces</option>
            {workspaces.map((w) => (
              <option key={w.id} value={w.id}>{w.name} ({w.id})</option>
            ))}
          </select>
        }
      >
        {wsList.status === 'loading' && !wsList.value ? (
          <div className="state loading"><Spinner size={16} /><span>Loading…</span></div>
        ) : wsList.error ? (
          <ErrorState error={wsList.error} onRetry={wsList.execute} />
        ) : (
          <DataTable
            columns={[
              { key: 'id', title: 'ID', width: '20%' },
              { key: 'name', title: 'Name' },
              { key: 'owner_id', title: 'Owner', width: '20%' },
              { key: 'created_at', title: 'Created' },
            ]}
            rows={workspaces}
            keyExtractor={(r) => r.id}
            emptyTitle="No workspaces"
            emptyMessage="Create a workspace to get started."
          />
        )}
        <div className="form-actions" style={{ marginTop: 12 }}>
          <InlineForm
            fields={[{ name: 'name', label: 'Name', placeholder: 'demo-space' }]}
            onSubmit={handleCreateWorkspace}
            submitLabel="Create Workspace"
            loading={wsCreate.status === 'loading'}
            error={wsCreate.error}
          />
        </div>
      </Section>

      <Section title="Nodes">
        {nodeList.status === 'loading' && !nodeList.value ? (
          <div className="state loading"><Spinner size={16} /><span>Loading…</span></div>
        ) : nodeList.error ? (
          <ErrorState error={nodeList.error} onRetry={nodeList.execute} />
        ) : (
          <DataTable
            columns={[
              { key: 'id', title: 'ID', width: '18%' },
              { key: 'name', title: 'Name' },
              { key: 'node_type', title: 'Type' },
              { key: 'region', title: 'Region' },
              { key: 'status', title: 'Status', render: (r) => <StatusBadge status={r.status} /> },
              { key: 'cpu_total', title: 'CPU' },
              { key: 'memory_total_mb', title: 'Mem MB' },
            ]}
            rows={nodes}
            keyExtractor={(r) => r.id}
            emptyTitle="No nodes"
            emptyMessage="Register nodes to see them here."
          />
        )}
        <div style={{ marginTop: 12 }}>
          <InlineForm
            fields={[
              { name: 'name', label: 'Name', placeholder: 'edge-01' },
              { name: 'node_type', label: 'Type', type: 'select', options: [{ value: 'edge', label: 'edge' }, { value: 'cloud', label: 'cloud' }], default: 'edge' },
              { name: 'region', label: 'Region', placeholder: 'us-east-1' },
              { name: 'cpu_total', label: 'CPU Total', type: 'number', placeholder: '4' },
              { name: 'memory_total_mb', label: 'Memory Total (MB)', type: 'number', placeholder: '8192' },
              { name: 'security_level', label: 'Security Level', type: 'number', placeholder: '0' },
              { name: 'tags', label: 'Tags', placeholder: 'gpu,high-mem' },
            ]}
            onSubmit={handleRegisterNode}
            submitLabel="Register Node"
            loading={nodeCreate.status === 'loading'}
            error={nodeCreate.error}
          />
        </div>
      </Section>

      <Section title="Tasks">
        {taskList.status === 'loading' && !taskList.value ? (
          <div className="state loading"><Spinner size={16} /><span>Loading…</span></div>
        ) : taskList.error ? (
          <ErrorState error={taskList.error} onRetry={() => taskList.execute(workspaceID)} />
        ) : (
          <DataTable
            columns={[
              { key: 'id', title: 'ID', width: '18%' },
              { key: 'task_name', title: 'Name' },
              { key: 'target_policy', title: 'Policy' },
              { key: 'priority', title: 'Priority' },
              { key: 'status', title: 'Status', render: (r) => <StatusBadge status={r.status} /> },
              { key: 'assigned_node', title: 'Node' },
              {
                key: 'actions',
                title: 'Actions',
                render: (r) => (
                  <button
                    className="btn btn-sm btn-ghost"
                    disabled={String(r.status).toLowerCase() === 'cancelled'}
                    onClick={() => handleCancel(r.id)}
                  >
                    Cancel
                  </button>
                ),
              },
            ]}
            rows={tasks}
            keyExtractor={(r) => r.id}
            emptyTitle="No tasks"
            emptyMessage="Create a task to see it here."
          />
        )}
        <div style={{ marginTop: 12 }}>
          <InlineForm
            fields={[
              { name: 'name', label: 'Name', placeholder: 'inference-job' },
              ...(workspaceID ? [] : [{ name: 'workspace_id', label: 'Workspace ID', placeholder: 'ws-xxx' }]),
              { name: 'target_policy', label: 'Policy', type: 'select', options: [{ value: 'auto', label: 'auto' }, { value: 'cloud', label: 'cloud' }, { value: 'edge', label: 'edge' }], default: 'auto' },
              { name: 'priority', label: 'Priority', type: 'number', placeholder: '1' },
              { name: 'security_level', label: 'Security Level', type: 'number', placeholder: '0' },
              { name: 'required_tags', label: 'Required Tags', placeholder: 'gpu' },
              { name: 'cpu', label: 'CPU', type: 'number', placeholder: '1' },
              { name: 'memory_mb', label: 'Memory MB', type: 'number', placeholder: '512' },
              { name: 'runtime_type', label: 'Runtime Type', placeholder: 'docker' },
              { name: 'runtime_image', label: 'Image', placeholder: 'nginx:latest' },
              { name: 'runtime_command', label: 'Command', placeholder: 'nginx -g "daemon off;"' },
            ]}
            onSubmit={handleCreateTask}
            submitLabel="Create Task"
            loading={taskCreate.status === 'loading'}
            error={taskCreate.error}
          />
        </div>
      </Section>
    </div>
  );
}
