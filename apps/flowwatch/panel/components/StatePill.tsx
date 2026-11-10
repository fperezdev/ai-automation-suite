import type { Summary } from "@/lib/api";

export function StatePill({ summary }: { summary: Summary }) {
  if (summary.runs === 0) return <span className="pill" data-tone="idle">sin datos</span>;
  if (summary.consecutive_errors > 0)
    return (
      <span className="pill" data-tone="error">
        alerta · {summary.consecutive_errors} {summary.consecutive_errors === 1 ? "seguido" : "seguidos"}
      </span>
    );
  if (summary.errors > 0) return <span className="pill" data-tone="warn">con fallos</span>;
  return <span className="pill" data-tone="ok">sano</span>;
}
