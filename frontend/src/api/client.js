const DEFAULT_API_URL = '';

function getBase() {
  const raw = (window.__API_URL__ || '').trim();
  return raw || window.location.origin;
}

export function setApiBase(url) {
  window.__API_URL__ = url;
}

export function getApiBase() {
  return getBase();
}

function buildUrl(path) {
  const base = getBase().replace(/\/$/, '');
  const p = path.startsWith('/') ? path : `/${path}`;
  return `${base}${p}`;
}

function getToken() {
  try {
    return localStorage.getItem('gec_token') || '';
  } catch {
    return '';
  }
}

export function setToken(token) {
  try {
    if (token) localStorage.setItem('gec_token', token);
    else localStorage.removeItem('gec_token');
  } catch {}
}

export function getStoredUser() {
  try {
    const raw = localStorage.getItem('gec_user');
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

export function setStoredUser(user) {
  try {
    if (user) localStorage.setItem('gec_user', JSON.stringify(user));
    else localStorage.removeItem('gec_user');
  } catch {}
}

async function request(path, options = {}) {
  const url = buildUrl(path);
  const headers = {
    'Content-Type': 'application/json',
    ...(options.headers || {}),
  };
  const token = getToken();
  if (token) headers['Authorization'] = `Bearer ${token}`;

  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), options.timeout || 15000);

  try {
    const res = await fetch(url, {
      ...options,
      headers,
      signal: controller.signal,
    });
    clearTimeout(timeoutId);

    let body = null;
    const text = await res.text();
    try {
      body = text ? JSON.parse(text) : null;
    } catch {
      body = { raw: text };
    }

    if (!res.ok) {
      const msg = body?.message || body?.error || text || `HTTP ${res.status}`;
      const err = new Error(msg);
      err.status = res.status;
      err.body = body;
      throw err;
    }
    return body;
  } catch (err) {
    clearTimeout(timeoutId);
    if (err.name === 'AbortError') {
      const e = new Error('Request timed out.');
      e.status = 0;
      throw e;
    }
    throw err;
  }
}

export async function healthCheck() {
  return request('/healthz', { method: 'GET' });
}

export async function registerUser(username, password) {
  return request('/api/v1/register', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  });
}

export async function loginUser(username, password) {
  return request('/api/v1/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  });
}

export async function listWorkspaces() {
  return request('/api/v1/workspaces', { method: 'GET' });
}

export async function createWorkspace(name) {
  return request('/api/v1/workspaces', {
    method: 'POST',
    body: JSON.stringify({ name }),
  });
}

export async function listNodes() {
  return request('/api/v1/nodes', { method: 'GET' });
}

export async function registerNode(payload) {
  return request('/api/v1/nodes/register', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function heartbeatNode(nodeID, payload) {
  return request(`/api/v1/nodes/${nodeID}/heartbeat`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function listTasks(workspaceID) {
  const qs = workspaceID ? `?workspace_id=${encodeURIComponent(workspaceID)}` : '';
  return request(`/api/v1/tasks${qs}`, { method: 'GET' });
}

export async function getTask(taskID) {
  return request(`/api/v1/tasks/${taskID}`, { method: 'GET' });
}

export async function createTask(payload) {
  return request('/api/v1/tasks', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function cancelTask(taskID) {
  return request(`/api/v1/tasks/${taskID}/cancel`, { method: 'POST' });
}

export async function getTaskLogs(taskID) {
  return request(`/api/v1/tasks/${taskID}/logs`, { method: 'GET' });
}
