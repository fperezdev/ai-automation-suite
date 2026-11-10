# FlowWatch

Monitoreo de automatizaciones: recibe eventos de los flujos, guarda cada corrida y responde por texto
qué corrió, cuánto tardó y qué falló. Plan completo en [`../../docs/plan-flowwatch.md`](../../docs/plan-flowwatch.md).

Fase 1 en desarrollo. Sin LLM: todo es determinista.

## Arranque rápido

```bash
make fw-deps    # mongo :27018 y redis :6380 en Docker
make fw-run     # ingestor + worker en :8095
make fw-smoke   # 1.000 eventos sintéticos + idempotencia + summaries
make fw-test    # tests de validación y percentiles
make fw-eval    # set dorado: 30 casos con resultado esperado
make fw-panel-run   # panel Next.js en http://localhost:3100

# despliegue en k3s (k3d) y prueba de caída de pod
make k3d-up          # imágenes + cluster + manifests (:8196 API, :3101 panel)
make k3d-test-hard   # borra todos los pods durante la carga; debe dar 400/400 sin duplicados
```

## API

```bash
# evento de una corrida (202 aceptado, 409 si el run_id ya existe)
curl -s -X POST localhost:8095/v1/events -H 'Content-Type: application/json' -d '{
  "flow": "invoiceflow", "run_id": "run-000123", "status": "ok",
  "started_at": "2026-11-09T12:00:00Z", "finished_at": "2026-11-09T12:00:02.910Z",
  "items": 7, "meta": {"tenant": "sonrisa"}}'

curl -s "localhost:8095/v1/flows/invoiceflow/summary?days=7"
curl -s "localhost:8095/v1/flows/invoiceflow/runs?limit=5"
curl -s localhost:8095/healthz
curl -s localhost:8095/metrics
```

Variables: `MONGO_URI` (27018), `MONGO_DB` (`flowwatch`), `REDIS_ADDR` (6380), `REDIS_PASSWORD`,
`LISTEN` (`:8095`), `FLOWWATCH_TOKEN` (si se define, exige `Authorization: Bearer`), `RATE_MAX`
(60 eventos/min por flujo por defecto; el smoke usa 100000), `ALERT_FILE` o `ALERT_CMD`
(`ALERT_CMD="hermes send --group <id>"` en producción).

## Reglas implementadas

1. `run_id` repetido → `409`, sin reescribir la corrida (dedupe en Redis 24 h + índice único en Mongo).
2. `status=error` sin `error` → `400 invalid_error`.
3. Duración calculada de `started_at`/`finished_at`; ventana invertida → `400 invalid_window`.
4. 3 errores seguidos → una alerta por episodio; el contador se limpia al volver a `ok`.
5. p50/p95 por rango más cercano sobre corridas guardadas (nunca estimados).
6. Un reintento del emisor con el mismo `run_id` no duplica ni altera contadores.

## Medido

`make fw-smoke` (1.000 eventos, 5 flujos, 16 hilos): **1000/1000 aceptados**, ingesta ~1.200 ev/s,
reenvío de 200 → **200 × 409**, cola drena a 0 y los p50/p95 del API coinciden con el cálculo local
al milisegundo.

## Set dorado

`samples/golden.json` (generado por `make fw-golden`) define **30 casos** con su resultado esperado:
10 payloads inválidos con su código atómico, 13 eventos aceptados, 1 reenvío que debe dar `409`,
3 summaries con p50/p95 fijados de antemano y 2 verificaciones de alerta (una por episodio).

Medido: **30/30 · cola=0**. Las alertas quedan registradas en `fw_alerts_total{flow}` y se pueden
auditar sin mirar logs.

## Estructura

```
cmd/flowwatch/main.go        serve | worker | all
internal/rules/              validación y percentiles (puro, con tests)
internal/store/              Mongo (runs, events_raw con TTL) y Redis (cola, dedupe, contadores)
internal/server/             contrato HTTP
internal/worker/             consumo, guardado y alertas
internal/alert/              emisor (archivo o comando)
scripts/fw_smoke.py          prueba de humo re-ejecutable (1.000 eventos)
scripts/make_golden.py       genera el set dorado
scripts/fw_eval.py           eval del set dorado (30/30)
samples/golden.json          30 casos con expectativas
panel/                       panel Next.js en :3100 (ver panel/README.md)
Dockerfile                   imagen distroless de 20 MB para el API
../../k8s/flowwatch.yaml     namespace, mongo/redis con PVC, 2 réplicas, NodePorts
../../docs/deploy-k3d.md     despliegue y resultados de la prueba de caída
```
