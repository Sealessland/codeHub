export function StatusBadge({ status }) {
  const s = String(status || '').toLowerCase();
  const map = {
    healthy: 'ok',
    ok: 'ok',
    online: 'ok',
    running: 'ok',
    active: 'ok',
    completed: 'ok',
    success: 'ok',
    pending: 'warn',
    scheduled: 'warn',
    registering: 'warn',
    unhealthy: 'err',
    error: 'err',
    failed: 'err',
    offline: 'err',
    cancelled: 'neutral',
    unknown: 'neutral',
  };
  const kind = map[s] || 'neutral';
  return <span className={`badge badge-${kind}`}>{status || 'unknown'}</span>;
}
