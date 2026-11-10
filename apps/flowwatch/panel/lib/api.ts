const API = process.env.FLOWWATCH_API ?? "http://127.0.0.1:8095";
const TOKEN = process.env.FLOWWATCH_TOKEN ?? "";

export type Summary = {
  flow: string;
  runs: number;
  errors: number;
  p50_ms: number;
  p95_ms: number;
  last_run: string | null;
  consecutive_errors: number;
};

export type Run = {
  flow: string;
  run_id: string;
  status: "ok" | "error" | string;
  started_at: string;
  finished_at: string;
  duration_ms: number;
  items?: number;
  error?: string;
  meta?: Record<string, unknown>;
  received_at: string;
};

async function get<T>(path: string): Promise<T> {
  const res = await fetch(API + path, {
    cache: "no-store",
    headers: TOKEN ? { Authorization: `Bearer ${TOKEN}` } : {},
  });
  if (!res.ok) throw new Error(`${path} → HTTP ${res.status}`);
  return (await res.json()) as T;
}

export async function listFlows(): Promise<string[]> {
  const data = await get<{ flows: string[] | null }>("/v1/flows");
  return data.flows ?? [];
}

export function getSummary(flow: string, days = 7): Promise<Summary> {
  return get<Summary>(`/v1/flows/${encodeURIComponent(flow)}/summary?days=${days}`);
}

export async function getRuns(flow: string, limit = 60): Promise<Run[]> {
  const data = await get<{ runs: Run[] | null }>(
    `/v1/flows/${encodeURIComponent(flow)}/runs?limit=${limit}`,
  );
  return data.runs ?? [];
}

export async function overview(days = 7): Promise<{ flows: Summary[]; failed: boolean }> {
  const flows = await listFlows();
  const rows = await Promise.all(
    flows.map((f) =>
      getSummary(f, days).catch(() => ({
        flow: f,
        runs: 0,
        errors: 0,
        p50_ms: 0,
        p95_ms: 0,
        last_run: null,
        consecutive_errors: 0,
      })),
    ),
  );
  return {
    flows: rows.sort((a, b) => (b.last_run ?? "").localeCompare(a.last_run ?? "")),
    failed: false,
  };
}

export function fmtMs(ms: number): string {
  if (!ms) return "—";
  if (ms < 1000) return `${ms} ms`;
  return `${(ms / 1000).toFixed(ms % 1000 === 0 ? 0 : 1)} s`;
}

export function fmtPct(part: number, total: number): string {
  if (!total) return "—";
  return `${((part / total) * 100).toFixed(1)}%`;
}

export function fmtWhen(iso: string | null): string {
  if (!iso) return "sin corridas";
  const d = new Date(iso);
  const diff = Date.now() - d.getTime();
  const min = Math.round(diff / 60000);
  if (min < 1) return "recién";
  if (min < 60) return `hace ${min} min`;
  const h = Math.round(min / 60);
  if (h < 48) return `hace ${h} h`;
  return d.toLocaleDateString("es-CL", { day: "2-digit", month: "short" });
}
