export function ErrorState({ error, onRetry }) {
  const msg = error?.message || String(error || 'Error');
  return (
    <div className="error-state">
      <div className="error-title">Request failed</div>
      <div className="error-message">{msg}</div>
      {onRetry ? (
        <button className="btn btn-sm" onClick={onRetry}>
          Retry
        </button>
      ) : null}
    </div>
  );
}
