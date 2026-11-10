import Link from "next/link";
import { notFound } from "next/navigation";
import { ApiDown, Rail } from "@/components/Rail";
import { StatePill } from "@/components/StatePill";
import { fmtMs, fmtPct, fmtWhen, getRuns, getSummary, listFlows, overview, type Run, type Summary } from "@/lib/api";

export const dynamic = "force-dynamic";

type Params = { params: Promise<{ flow: string }> };

export default async function FlowPage({ params }: Params) {
  const { flow } = await params;
  const name = decodeURIComponent(flow);

  let rail: Summary[] = [];
  let summary: Summary | null = null;
  let runs: Run[] = [];
  let error: string | null = null;

  try {
    const [all, sum, list] = await Promise.all([overview(7), getSummary(name, 7), getRuns(name, 60)]);
    rail = all.flows;
    summary = sum;
    runs = list;
  } catch (e) {
    error = e instanceof Error ? e.message : String(e);
  }

  if (!error) {
    // un flujo que nunca mandó eventos no existe: 404 explícito en vez de tabla vacía
    const known = await listFlows().catch(() => null);
    if (known && !known.includes(name)) notFound();
  }

  const slowest = runs.reduce((m, r) => Math.max(m, r.duration_ms), 0);

  return (
    <div className="shell">
      <Rail flows={rail} active={name} />

      <main className="main">
        <div className="topbar">
          <h2 className="mono" style={{ fontSize: 20 }}>
            {name}
          </h2>
          <div className="meta">
            <Link href="/" style={{ textDecoration: "underline", textUnderlineOffset: 3 }}>
              Volver a todos
            </Link>
            {summary && <StatePill summary={summary} />}
          </div>
        </div>

        {error ? (
          <ApiDown error={error} />
        ) : summary ? (
          <>
            <dl className="strip" style={{ margin: 0 }}>
              <div>
                <dt>Corridas</dt>
                <dd className="mono">{summary.runs}</dd>
              </div>
              <div>
                <dt>Errores</dt>
                <dd className={"mono" + (summary.errors ? " bad" : "")}>
                  {summary.errors}
                  {summary.errors > 0 && <small>({fmtPct(summary.errors, summary.runs)})</small>}
                </dd>
              </div>
              <div>
                <dt>p50</dt>
                <dd className="mono">{fmtMs(summary.p50_ms)}</dd>
              </div>
              <div>
                <dt>p95</dt>
                <dd className="mono">{fmtMs(summary.p95_ms)}</dd>
              </div>
              <div>
                <dt>Fallos seguidos</dt>
                <dd className={"mono" + (summary.consecutive_errors ? " bad" : "")}>
                  {summary.consecutive_errors}
                  <small>se alerta al tercer fallo</small>
                </dd>
              </div>
              <div>
                <dt>Última corrida</dt>
                <dd style={{ fontSize: 15 }}>{fmtWhen(summary.last_run)}</dd>
              </div>
            </dl>

            <div className="section-head" style={{ marginTop: 30 }}>
              <h3>Últimas corridas</h3>
              <span className="mono">{runs.length} de {summary.runs}</span>
            </div>

            {runs.length === 0 ? (
              <div className="empty">
                <h3>Sin corridas en la ventana</h3>
                <p>
                  Hubo eventos pero ninguno con <code className="mono">started_at</code> en los últimos 7
                  días. Los eventos fuera de ventana se guardan igual: amplía el rango del resumen para verlos.
                </p>
              </div>
            ) : (
              <div className="tablewrap">
            <table>
                <thead>
                  <tr>
                    <th>Estado</th>
                    <th>run_id</th>
                    <th className="num">Duración</th>
                    <th className="num">Ítems</th>
                    <th>Error</th>
                    <th className="num">Inicio</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map((r) => (
                    <tr key={r.run_id}>
                      <td>
                        <span className="pill" data-tone={r.status === "error" ? "error" : "ok"}>
                          {r.status}
                        </span>
                      </td>
                      <td className="mono" style={{ fontSize: 12 }}>
                        {r.run_id}
                      </td>
                      <td className="num mono">
                        {fmtMs(r.duration_ms)}
                        {slowest > 0 && r.duration_ms === slowest && (
                          <span style={{ color: "var(--muted)", marginLeft: 6 }}>máx</span>
                        )}
                      </td>
                      <td className="num mono">{r.items ?? "—"}</td>
                      <td className="err" title={r.error ?? ""}>
                        {r.error ?? ""}
                      </td>
                      <td className="num" style={{ color: "var(--muted)" }}>
                        {fmtWhen(r.started_at)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            )}

            <p className="footnote">
              Ventana de 7 días · duración medida en el evento (<code className="mono">finished_at − started_at</code>),
              no en el ingestor.
            </p>
          </>
        ) : null}
      </main>
    </div>
  );
}
