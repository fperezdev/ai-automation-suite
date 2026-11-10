# FlowWatch en k3s (k3d)

Despliegue real del stack en un cluster de un nodo para comprobar lo que un `docker run` no
demuestra: que un pod puede morir sin perder eventos ni duplicar corridas.

## Piezas

| Objeto | Imagen | Rol |
|---|---|---|
| `deploy/flowwatch` (x2) | `flowwatch:0.1.0` (20,6 MB, distroless) | ingestor + worker en el mismo binario |
| `deploy/panel` | `flowwatch-panel:0.1.0` (Next standalone) | panel en `:3100`, apunta a `http://flowwatch:8095` |
| `deploy/mongo` + PVC 2 Gi | `mongo:7` | payloads de las corridas |
| `deploy/redis` + PVC 512 Mi | `redis:7-alpine` (AOF) | cola, dedupe y contadores de alerta |

Dos réplicas de `flowwatch` porque el estado vive fuera del proceso: cualquiera atiende
`POST /v1/events` y cualquiera drena la cola de Redis.

## Arranque

```sh
make k3d-images     # docker build de las dos imágenes
make k3d-up         # cluster + import + apply + rollout
curl localhost:8196/healthz
open http://localhost:3101
```

Puertos del host: **8196 → API**, **3101 → panel** (30080/30081 dentro del cluster). No se toca
nada de `suite-api` (8090), n8n ni los puertos locales de FlowWatch (8095/3100).

## Prueba de caída de pod

```sh
make k3d-test               # borra un pod y mide
make k3d-test-hard          # borra TODOS los pods de flowwatch y mide
```

El script (`apps/flowwatch/scripts/k3d_kill_test.py`) manda 200 eventos con el servicio sano y
otros 200 justo cuando mata los pods, reintentando sólo ante error de conexión o 5xx. Después
comprueba cola en 0, deployment `Available` con 2 réplicas, y por cada flujo: 40 corridas únicas
(sin duplicar la reentrega: el `409 duplicate_run` del dedupe de Redis cuenta como éxito) y el
número exacto de errores. El último criterio borra el pod de Mongo: las cifras deben sobrevivir
gracias al PVC.

### Resultado medido (2026-11-09, k3d v5.9.0 / k3s v1.35.5)

```
PASS  1. servicio completo  ok=200 dup=0 err=0
PASS  2. con un pod caído  ok=200 dup=0 err=0 pod=todos 4.3s
PASS  3a. deployment Available  replicas=2
PASS  3b. cola drenada  depth=0
PASS  4. sin pérdidas ni duplicados
PASS  5. datos tras reiniciar Mongo  PVC conserva las corridas
```

Con los dos pods de pie: 200/200 en la fase 1. Borrando **todos** los pods de `flowwatch` en
mitad de la fase 2: 200/200 igual, 0 duplicados, 0 pérdidas, servicio de vuelta en ~4 s. El
tráfico que llegó sin endpoints se reintentó y entró al pod nuevo; las corridas ya encoladas se
drenaron desde Redis (AOF).

Además, el mismo set dorado que corre contra el API local pasa igual contra el cluster:
`python3 scripts/fw_eval.py --base http://127.0.0.1:8196` → `30/30 · cola=0`.

## Operación

```sh
kubectl -n flowwatch get pods -o wide
kubectl -n flowwatch logs deploy/flowwatch -f
kubectl -n flowwatch exec deploy/mongo -- mongosh flowwatch --quiet --eval 'db.runs.countDocuments()'
make k3d-down        # borra el cluster (los PVC se van con él)
```

## Limpieza de datos de prueba

```sh
kubectl -n flowwatch exec deploy/mongo -- mongosh flowwatch --quiet --eval 'db.runs.deleteMany({flow: /^(kt|gk)-/})'
kubectl -n flowwatch exec deploy/redis -- redis-cli FLUSHALL   # instancia dedicada a FlowWatch
```

Las corridas del smoke (`invoiceflow`, `leadgen`, `leadscore`, `replydesk`, `reportbot`) son las
que se ven en la captura del panel y sirven como datos de demostración.

## Límites conocidos

- Un solo nodo y volume `local-path`: no hay alta disponibilidad real del almacenamiento; si muere
  el nodo, Mongo vuelve con el mismo PVC pero hubo corte.
- Sin ingress: se entra por NodePort y el panel usa `http://flowwatch:8095` dentro del cluster.
- Redis sin contraseña, dentro de la red del cluster (el API tampoco exige token en este despliegue;
  `FLOWWATCH_TOKEN` queda para cuando haya ingreso público).
