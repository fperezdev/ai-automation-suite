# FlowWatch — plan de construcción (fase 1)

Monitoreo de automatizaciones: recibe eventos de los flujos (n8n, agentes, cron), los guarda, calcula
latencias y fallos, y avisa por Telegram. Es la pieza de observabilidad que hoy no tiene la suite.

Estado: **plan aprobado, sin código**. Documento primero, código después.

## 1. Problema

Los demos de la suite corren en n8n sin registro propio: si un flujo falla a las 3 de la mañana, nadie
se entera hasta que el cliente reclama. n8n tiene executions, pero no responde por texto la pregunta
que el cliente hace: *"¿está corriendo todo bien este mes y qué falló?"*.

Cliente: el mismo de los agentes (pymes con 2–5 flujos en producción) y, como retainer, quien paga
mantenimiento mensual.

## 2. Alcance fase 1 (cerrado)

| Módulo | Qué hace | Stack |
|---|---|---|
| `ingestor` | Recibe eventos por HTTP, valida, encola y responde 202 | Go 1.2x, binario único |
| `worker` | Saca de la cola, deduplica, guarda corrida y detecta fallos seguidos | Go (mismo binario, subcomando) |
| `store` | Corridas, eventos crudos y definición de flujos | MongoDB 7 |
| `queue` | Cola de eventos y contador de fallos por flujo | Redis 7 |
| `panel` | Lista de flujos, últimas corridas, p50/p95, reintentos, detalle | Next.js (App Router) |
| `deploy` | Manifiestos y script de despliegue en k3s single-node | k3s + Helm chart propio |

Fuera de alcance (fase 2): app Android en Kotlin, autenticación multiusuario, facturación, retención
automática de datos, alertas por correo.

## 3. Contrato del ingestor

```
POST /v1/events
Authorization: Bearer <FLOWWATCH_TOKEN>
Content-Type: application/json

{
  "flow": "invoiceflow",            // requerido, slug [a-z0-9-]{2,40}
  "run_id": "01J...",               // requerido, idempotencia
  "status": "ok|error",             // requerido
  "started_at": "2026-11-09T12:00:00Z",
  "finished_at": "2026-11-09T12:00:03Z",
  "items": 7,                        // opcional, entero >= 0
  "error": "timeout upstream",       // requerido si status=error
  "meta": { }                        // opcional, JSON <= 8 KB
}
```

Respuestas: `202` aceptado, `400` payload inválido (con motivo atómico), `401` token, `409` run_id ya
visto, `429` si el flujo supera 60 eventos/minuto.

```
GET /v1/flows/{flow}/summary?days=7
{ "flow":"invoiceflow", "runs":128, "errors":3, "p50_ms":2910, "p95_ms":4820,
  "last_run":"2026-11-09T12:00:03Z", "consecutive_errors":0 }
```

```
GET /healthz     → 200 {"ok":true,"queue_depth":0,"mongo":"ok","redis":"ok"}
GET /metrics     → texto Prometheus (contadores por flujo y estado)
```

## 4. Esquema MongoDB (`flowwatch`)

```js
// flows
{ _id: "invoiceflow", name: "InvoiceFlow", created_at: Date, tokens: [String], active: true }

// runs  (una por corrida)
{ _id: ObjectId, flow: "invoiceflow", run_id: "01J...", status: "ok"|"error",
  started_at: Date, finished_at: Date, duration_ms: Number, items: Number,
  error: String|null, meta: Object, received_at: Date }

// events_raw  (payload original, para auditoría; TTL 30 días)
{ _id: ObjectId, flow: String, run_id: String, payload: Object, at: Date }

// Índices
db.runs.createIndex({ flow: 1, started_at: -1 })
db.runs.createIndex({ run_id: 1 }, { unique: true })
db.events_raw.createIndex({ at: 1 }, { expireAfterSeconds: 2592000 })
```

Redis:
- `fw:queue` — lista `LPUSH` / `BRPOP` (1 worker en fase 1, N en k8s).
- `fw:consec:<flow>` — contador de errores seguidos (`INCR` en error, `DEL` en ok).
- `fw:dedupe:<run_id>` — `SET NX EX 86400` para idempotencia barata antes de Mongo.
- `fw:rate:<flow>` — ventana de 60 s para el 429.

## 5. Reglas deterministas (sin LLM en el camino)

1. `run_id` repetido → `409`, no se reescribe la corrida.
2. `status=error` sin `error` → `400 invalid_error`.
3. `duration_ms` se calcula de las marcas; si `finished_at < started_at` → `400 invalid_window`.
4. 3 errores seguidos en un flujo → alerta Telegram (una sola vez hasta que vuelva a `ok`).
5. p50/p95 se calculan en el panel con datos guardados; nunca se estiman.
6. Reintento del emisor (mismo `run_id`) no duplica ni altera contadores.

## 6. Criterios de aceptación

- 1.000 eventos sintéticos de 30 flujos ingeridos con **0 pérdidas** y `p95` de ingesta < 50 ms.
- Los mismos 1.000 reenviados: **0 corridas nuevas** (idempotencia al 100 %).
- Panel: p50/p95 del set coinciden con el cálculo en Python sobre el mismo dataset (tolerancia 1 ms).
- Alerta Telegram verificada: descuenta 3 errores seguidos y emite **un** mensaje por episodio.
- `--dry` del deploy en k3s: pods `Ready`, `/healthz` 200, panel responde 200 y sobrevive a
  `kubectl delete pod` del worker (reprograma y sigue consumiendo).
- Set dorado de 30 corridas con resultados esperados por caso (status, duración, alerta sí/no),
  corrido con un script de eval que imprime `30/30`.
- Costo de LLM: **US$ 0** (no hay LLM en fase 1).

## 7. Datos y demo

- Datos **sintéticos y declarados**: 5 flujos con nombre real de la suite (invoiceflow, replydesk,
  leadscore, reportbot, leadgen) y 30 corridas cada uno, con errores inyectados conocidos.
- Video de 60 s con el panel real: cola, p50/p95, un flujo en rojo y la alerta llegando a Telegram.
- Página `case/flowwatch.html` + tarjeta en `#casos` cuando esté cerrado.

## 8. Infra en el homelab

| Servicio | Puerto host | Nota |
|---|---|---|
| `flowwatch-ingestor` | 8095 | Go, fuera de Docker en desarrollo |
| `flowwatch-mongo` | 27018 | `mongo:7`, volumen `fw_mongo` |
| `flowwatch-redis` | 6380 | `redis:7-alpine`, `appendonly yes` |
| `flowwatch-panel` | 3100 | `next dev` en desarrollo, build en k3s |
| k3s | — | namespace `flowwatch`, chart en `deploy/chart/` |

No se toca `suite-api` (8090), `n8n` ni el Postgres de la suite.

## 9. Orden de trabajo

1. `ingestor` + Redis + Mongo en compose, con `/healthz` y el contrato de arriba.
2. `worker` con dedupe, contadores y alerta Telegram (`hermes send`).
3. Set dorado + eval (`30/30`).
4. Panel Next.js: lista, detalle, p50/p95.
5. Emisores de prueba: nodo HTTP request de n8n apuntando al ingestor.
6. k3s: namespace, chart, prueba de caída de pod.
7. Docs (`docs/modulo-06-flowwatch.md`), video 60 s, página de caso y tarjeta en el sitio.

## 10. Habilidades que respalda

Go · Redis · MongoDB · Next.js · Kubernetes (k3s). **Kotlin queda fuera** de fase 1: exigiría toolchain
Android y no aporta a la venta actual; se retoma solo si aparece un cliente que pida alertas móviles.
