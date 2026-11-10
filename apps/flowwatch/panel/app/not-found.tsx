import Link from "next/link";

export default function NotFound() {
  return (
    <main className="main" style={{ maxWidth: 720 }}>
      <div className="topbar">
        <h2>Ese flujo no existe</h2>
      </div>
      <div className="empty">
        <h3>Ningún evento registrado</h3>
        <p>
          El nombre no aparece en FlowWatch. Un flujo existe desde el primer evento que manda; revisa la
          ortografía en el campo <code className="mono">flow</code> del POST.
        </p>
        <p>
          <Link href="/" style={{ textDecoration: "underline", textUnderlineOffset: 3 }}>
            Ver todos los flujos
          </Link>
        </p>
      </div>
    </main>
  );
}
