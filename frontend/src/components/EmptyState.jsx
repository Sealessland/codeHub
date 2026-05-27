export function EmptyState({ title, message, action }) {
  return (
    <div className="empty-state">
      <div className="empty-title">{title || 'No data'}</div>
      <div className="empty-message">{message || 'Nothing to show yet.'}</div>
      {action ? <div className="empty-action">{action}</div> : null}
    </div>
  );
}
