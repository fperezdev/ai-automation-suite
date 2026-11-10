# Panel de FlowWatch

Next.js 16 (App Router, server components) que lee el API de FlowWatch y muestra el estado de las
automatizaciones. **No escribe nada**: sólo `GET /v1/flows`, `/summary` y `/runs`.

## Arranque

```sh
make fw-deps          # mongo + redis
make fw-run           # ingestor + worker en :8095
make fw-smoke         # datos de prueba (opcional)
make fw-panel-deps    # npm install
make fw-panel-build
make fw-panel-run     # http://localhost:3100
```

Variables del panel:

| Variable | Default | Uso |
|---|---|---|
| `FLOWWATCH_API` | `http://127.0.0.1:8095` | base del API, se lee en el servidor |
| `FLOWWATCH_TOKEN` | vacío | sólo si el ingestor corre con `FLOWWATCH_TOKEN` |

El token nunca llega al navegador: los `fetch` ocurren en el servidor.

## Rutas

- `/` — todos los flujos: corridas, errores (y su porcentaje), p50, p95, último inicio, estado.
- `/flows/<flow>` — franja de métricas y las últimas 60 corridas con `run_id`, duración, ítems y motivo del error.
- 404 en español si el flujo nunca mandó eventos.

## Decisiones de interfaz

- Modo **Operate**: densidad y consistencia antes que expresión. Una sola familia tipográfica
  (Montserrat) y monoespaciada (JetBrains Mono) sólo para datos y medición.
- Métricas en una franja continua con filetes, no en tarjetas: se escanea en una pasada.
- Cifras con `tabular-nums` y alineadas a la derecha, para que 120 ms y 4,8 s se comparen de un vistazo.
- Estado en tres niveles: verde (sano), ámbar (fallos en la ventana), rojo (racha que ya disparó alerta),
  gris (sin datos). Leyenda en el rail.
- Un flujo sin corridas en la ventana muestra "sin datos" y **no** la racha de Redis: la alerta sólo
  tiene sentido con actividad reciente.
- El detalle usa el mismo reloj que el resumen (`started_at`), no `received_at`, para que "última
  corrida" y la tabla no se contradigan.
- Sin JS de cliente: cada vista es HTML renderizado en el servidor; recargar es la única interacción.
