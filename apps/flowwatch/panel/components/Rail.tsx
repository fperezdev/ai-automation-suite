import Link from "next/link";
import type { Summary } from "@/lib/api";
import { fmtWhen } from "@/lib/api";

export function Rail({ flows, active }: { flows: Summary[]; active?: string }) {
  return (
    <aside className="rail">
      <div className="brand">
        <h1>FlowWatch</h1>
        <p>Observabilidad de automatizaciones</p>
      </div>

      <nav aria-label="Flujos">
        <div className="rail-label">Flujos</div>
        <ul className="flows">
          <li>
            <Link href="/" data-active={active ? "false" : "true"}>
              <span className="dot" data-state="idle" />
              <span className="name">Todos los flujos</span>
            </Link>
          </li>
          {flows.map((f) => (
            <li key={f.flow}>
              <Link href={`/flows/${encodeURIComponent(f.flow)}`} data-active={active === f.flow ? "true" : "false"}>
                <span
                  className="dot"
                  data-state={
                    f.runs === 0 ? "idle" : f.consecutive_errors > 0 ? "error" : f.errors > 0 ? "warn" : "ok"
                  }
                />
                <span className="name">{f.flow}</span>
                <span className="tail mono">{f.runs}</span>
              </Link>
            </li>
          ))}
        </ul>
      </nav>

      <div className="rail-foot">
        <span className="legend">
          <span className="dot" data-state="ok" /> sano
          <span className="dot" data-state="warn" /> con fallos
          <span className="dot" data-state="error" /> en alerta
          <span className="dot" data-state="idle" /> sin datos
        </span>
        <span>Ventana: últimos 7 días</span>
      </div>
    </aside>
  );
}

export function ApiDown({ error }: { error: string }) {
  return (
    <div className="alert">
      <strong>El API de FlowWatch no responde</strong>
      <p>{error}</p>
      <p style={{ marginTop: 8 }}>
        Levántalo con <code className="mono">make fw-run</code> y recarga esta página.
      </p>
    </div>
  );
}
