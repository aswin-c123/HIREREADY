export function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="card" role="alert" style={{ padding: 24, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 16 }}>
      <p style={{ flex: 1 }}>{message}</p>
      <button type="button" className="btn" onClick={onRetry}>Try again</button>
    </div>
  );
}

export function Loading({ label }: { label: string }) {
  return (
    <p className="muted" role="status" style={{ display: "flex", alignItems: "center", gap: 8 }}>
      <span className="spinner" aria-hidden="true" />
      {label}
    </p>
  );
}
