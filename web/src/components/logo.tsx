export function Logo({ className = "" }: { className?: string }) {
  return (
    <span className={`inline-flex items-center gap-2 font-semibold tracking-tight ${className}`}>
      <svg viewBox="0 0 64 64" className="size-7" aria-hidden>
        <rect width="64" height="64" rx="14" fill="var(--panel-2)" />
        <rect x="12" y="15" width="40" height="26" rx="4" fill="none" stroke="currentColor" strokeWidth="4" />
        <path d="M24 49h16" stroke="currentColor" strokeWidth="4" strokeLinecap="round" />
        <circle cx="32" cy="28" r="5" fill="var(--accent)" />
      </svg>
      MyPC
    </span>
  );
}
