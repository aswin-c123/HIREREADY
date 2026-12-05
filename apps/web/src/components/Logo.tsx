export function LogoMark({ size = 20 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="10" style={{ fill: "none", stroke: "var(--color-ink-2)", strokeWidth: 1.5 }} />
      <circle cx="12" cy="12" r="6" style={{ fill: "var(--color-accent)" }} />
    </svg>
  );
}
