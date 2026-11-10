import Link from "next/link";
import { ApiDown, Rail } from "@/components/Rail";
import { StatePill } from "@/components/StatePill";
import { fmtMs, fmtPct, fmtWhen, overview, type Summary } from "@/lib/api";

export const dynamic = "force-dynamic";

export default async function Page() {
  let flows: Summary[] = [];
  let error: string | null = null;
  try {
    flows = (await overview(7)).flows;
  } catch (e) {
    error = e instanceof Error ? e.message : String(e);
  }

  const totalRuns = flows.reduce((n, f) => n + f.runs, 0);
  const totalErrors = flows.reduce((n, f) => n + f.errors, 0);

  return (
    <div className="shell">
      <Rail flows={flows} />

      <main className="main">
        <div className="topbar">
          <h2>Todos los flujos</h2>
          <div className="meta">
            <span className="mono">{totalRuns} corridas</span>
            <span>{totalErrors} con error</span>
          </div>
        </div>

        {error ? (
          <ApiDown error={error} />
        ) : flows.length === 0 ? (
          <div className="empty">
            <h3>Todavía no hay flujos registrados</h3>
            <p>
              Un flujo aparece la primera vez que manda un evento. El contrato es un POST por corrida,
              con <code className="mono">run_id</code> único: reenviarlo devuelve 409 y no duplica datos.
            </p>
            <pre>{`curl -X POST http://localhost:8095/v1/events \
  -H 'Content-Type: application/json' \
  -d '{"flow":"invoiceflow","run_id":"run-0001","status":"ok",
       "started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:02Z","items":4}'`}</pre>
          </div>
        ) : (
          <>
            <div className="tablewrap">
            <table>
              <thead>
                <tr>
                  <th>Flujo</th>
                  <th className="num">Corridas</th>
                  <th className="num">Errores</th>
                  <th className="num">p50</th>
                  <th className="num">p95</th>
                  <th className="num">Último inicio</th>
                  <th>Estado</th>
                </tr>
              </thead>
              <tbody>
                {flows.map((f) => (
                  <tr key={f.flow}>
                    <td>
                      <Link href={`/flows/${encodeURIComponent(f.flow)}`} className="mono">
                        {f.flow}
                      </Link>
                    </td>
                    <td className="num mono">{f.runs}</td>
                    <td className="num mono">
                      {f.errors}
                      {f.errors > 0 && <span style={{ color: "var(--muted)" }}>({fmtPct(f.errors, f.runs)})</span>}
                    </td>
                    <td className="num mono">{fmtMs(f.p50_ms)}</td>
                    <td className="num mono">{fmtMs(f.p95_ms)}</td>
                    <td className="num">{fmtWhen(f.last_run)}</td>
                    <td>
                      <StatePill summary={f} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            </div>
            <p className="footnote">
              Últimos 7 días. El detalle de una corrida incluye su <code className="mono">meta</code> tal
              como llegó, sin transformar.
            </p>
          </>
        )}
      </main>
    </div>
  );
}
