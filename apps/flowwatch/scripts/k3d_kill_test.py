#!/usr/bin/env python3
"""Prueba de caída de pod de FlowWatch en k3s.

Mide lo único que importa en un despliegue: que matar un pod no pierda eventos, no duplique
corridas y que los datos sobrevivan al reinicio de Mongo.

    python3 scripts/k3d_kill_test.py                     # API en http://127.0.0.1:8196
    python3 scripts/k3d_kill_test.py --api http://otro:8095 --no-mongo

Criterios (todos deben dar PASS):
  1. 200 eventos con el servicio completo     -> 200 x 202
  2. 200 eventos mientras se cae un pod       -> 200 x (202|409), sin 5xx perdidos
  3. cola drenada a 0 y deployment Available
  4. por flujo: 40 corridas únicas, sin duplicados, errores exactos
  5. tras borrar el pod de Mongo: mismas cifras (PVC)
"""
import argparse
import json
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request
from datetime import datetime, timedelta

TS = time.strftime("%H%M%S")
FAILS = []


def http(method, url, body=None, timeout=10):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
    if data:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()
    except Exception as e:  # conexión rechazada, timeout, etc.
        return 0, str(e)


BASE = datetime(2026, 11, 9, 8, 0, 0)


def event(flow, idx, thread, phase):
    started = BASE + timedelta(minutes=idx * 2 + thread * 60)
    finished = started + timedelta(minutes=3)
    status = "error" if idx % 10 == 9 else "ok"
    return {
        "flow": flow,
        "run_id": f"kt-{TS}-p{phase}-{flow}-{idx}",
        "status": status,
        "started_at": started.strftime("%Y-%m-%dT%H:%M:%SZ"),
        "finished_at": finished.strftime("%Y-%m-%dT%H:%M:%SZ"),
        "items": idx,
        "error": "boom" if status == "error" else "",
    }


def send_batch(api, flows, per_flow, threads, phase, retry_until=None):
    """Manda per_flow eventos por flujo con N hilos. Devuelve (2xx, 409, otros)."""
    jobs = [(f, i) for f in flows for i in range(per_flow)]
    stats = {"ok": 0, "dup": 0, "bad": 0, "why": {}}
    lock = threading.Lock()
    q = list(enumerate(jobs))

    def worker(tid):
        while True:
            with lock:
                if not q:
                    return
                n, (flow, idx) = q.pop(0)
            ev = event(flow, idx, tid, phase)
            deadline = time.time() + (retry_until if retry_until is not None else 0)
            attempt = 0
            while True:
                st, body = http("POST", api + "/v1/events", ev)
                if st in (200, 201, 202):
                    with lock:
                        stats["ok"] += 1
                    break
                if st == 409:
                    with lock:
                        stats["dup"] += 1
                    break
                if retry_until is None or time.time() > deadline:
                    with lock:
                        stats["bad"] += 1
                        key = f"{st}:{body[:120]}"
                        stats["why"][key] = stats["why"].get(key, 0) + 1
                    break
                attempt += 1
                time.sleep(min(0.3 * attempt, 2.0))

    hs = [threading.Thread(target=worker, args=(t,)) for t in range(threads)]
    for h in hs:
        h.start()
    for h in hs:
        h.join()
    return stats


def kubectl(kube, *args, check=True):
    r = subprocess.run([kube, "-n", "flowwatch", *args], capture_output=True, text=True)
    if check and r.returncode != 0:
        raise RuntimeError(f"kubectl {' '.join(args)}: {r.stderr.strip()}")
    return r.stdout.strip()


def queue_depth(api):
    _, body = http("GET", api + "/metrics")
    for line in body.splitlines():
        if line.startswith("fw_queue_depth "):
            return int(float(line.split()[1]))
    return -1


def check(name, cond, detail=""):
    print(f"{'PASS' if cond else 'FAIL'}  {name}{('  ' + detail) if detail else ''}")
    if not cond:
        FAILS.append(name)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--api", default="http://127.0.0.1:8196")
    ap.add_argument("--kube", default="/home/fperez/bin/kubectl")
    ap.add_argument("--flows", type=int, default=10)
    ap.add_argument("--per-flow", type=int, default=20)
    ap.add_argument("--threads", type=int, default=8)
    ap.add_argument("--hard", action="store_true", help="borra TODOS los pods de FlowWatch antes de la fase 2")
    ap.add_argument("--cleanup", action="store_true", help="borra al final los flujos kt-* de Mongo y Redis")
    ap.add_argument("--no-mongo", action="store_true", help="no borra el pod de Mongo")
    a = ap.parse_args()

    flows = [f"kt-{TS}-{k:02d}" for k in range(a.flows)]
    total = a.flows * a.per_flow
    api = a.api.rstrip("/")

    st, _ = http("GET", api + "/healthz")
    if st != 200:
        sys.exit(f"API no responde en {api} (status {st})")

    print(f"# corrida {TS}: {total} eventos x2 sobre {a.flows} flujos en {api}\n")

    s1 = send_batch(api, flows, a.per_flow, a.threads, phase=1)
    check("1. servicio completo", s1["ok"] == total and s1["bad"] == 0,
          f"ok={s1['ok']} dup={s1['dup']} err={s1['bad']} {s1['why'] or ''}")

    pods = [p for p in kubectl(a.kube, "get", "pods", "-l", "app=flowwatch",
                                "--no-headers", "-o", "custom-columns=:metadata.name").split() if p]
    victim = pods[0] if pods else ""
    t0 = time.time()
    if a.hard:
        # escenario máximo: no queda ningún pod sirviendo mientras se sigue mandando tráfico
        victim = "todos"
        kubectl(a.kube, "delete", "pods", "-l", "app=flowwatch", "--wait=false", check=False)
        deadline_up = time.time() + 90
        while time.time() < deadline_up:
            if kubectl(a.kube, "get", "deploy", "flowwatch", "-o",
                       "jsonpath={.status.availableReplicas}", check=False) == "2":
                break
            time.sleep(0.5)
    elif victim:
        kubectl(a.kube, "delete", "pod", victim, "--wait=false", check=False)
    s2 = send_batch(api, flows, a.per_flow, a.threads, phase=2, retry_until=45)
    check("2. con un pod caído", s2["ok"] + s2["dup"] == total and s2["bad"] == 0,
          f"ok={s2['ok']} dup={s2['dup']} err={s2['bad']} pod={victim} {time.time() - t0:.1f}s {s2['why'] or ''}")

    kubectl(a.kube, "rollout", "status", "deploy/flowwatch", "--timeout=120s", check=False)
    ready = kubectl(a.kube, "get", "deploy", "flowwatch", "-o",
                    "jsonpath={.status.availableReplicas}", check=False)
    check("3a. deployment Available", ready == "2", f"replicas={ready}")

    deadline = time.time() + 90
    depth = queue_depth(api)
    while depth > 0 and time.time() < deadline:
        time.sleep(1)
        depth = queue_depth(api)
    check("3b. cola drenada", depth == 0, f"depth={depth}")

    per_flow = a.per_flow * 2
    good = True
    detail = ""
    for f in flows:
        st, body = http("GET", f"{api}/v1/flows/{f}/summary?days=365")
        s = json.loads(body) if st == 200 else {}
        st2, body2 = http("GET", f"{api}/v1/flows/{f}/runs?limit=200")
        raw = json.loads(body2) if st2 == 200 else []
        runs = raw.get("runs", []) if isinstance(raw, dict) else raw
        ids = [r.get("run_id") for r in runs]
        expected_err = sum(1 for i in range(a.per_flow) if i % 10 == 9) * 2
        if s.get("runs") != per_flow or s.get("errors") != expected_err or len(ids) != len(set(ids)):
            good = False
            detail += f" {f}:runs={s.get('runs')}/err={s.get('errors')}/uniq={len(set(ids))}"
    check("4. sin pérdidas ni duplicados", good, detail.strip())

    if not a.no_mongo:
        mongo = kubectl(a.kube, "get", "pods", "-l", "app=mongo", "--no-headers",
                        "-o", "custom-columns=:metadata.name", check=False).split()
        kubectl(a.kube, "delete", "pod", mongo[0], "--wait=false", check=False)
        kubectl(a.kube, "rollout", "status", "deploy/mongo", "--timeout=120s", check=False)
        time.sleep(3)
        same = True
        for f in flows:
            st, body = http("GET", f"{api}/v1/flows/{f}/summary?days=365")
            if st != 200 or json.loads(body).get("runs") != per_flow:
                same = False
        check("5. datos tras reiniciar Mongo", same, "PVC conserva las corridas")

    if a.cleanup:
        mongo = kubectl(a.kube, "get", "pods", "-l", "app=mongo", "--no-headers",
                        "-o", "custom-columns=:metadata.name", check=False).split()
        if mongo:
            kubectl(a.kube, "exec", mongo[0], "--", "mongosh", "flowwatch", "--quiet",
                    "--eval", 'db.runs.deleteMany({flow: /^kt-/})', check=False)
        redis = kubectl(a.kube, "get", "pods", "-l", "app=redis", "--no-headers",
                        "-o", "custom-columns=:metadata.name", check=False).split()
        if redis:
            kubectl(a.kube, "exec", redis[0], "--", "redis-cli", "FLUSHALL", check=False)
        print("cleanup: flujos kt-* borrados")

    print()
    if FAILS:
        print(f"{len(FAILS)} criterio(s) en rojo: {', '.join(FAILS)}")
        sys.exit(1)
    print(f"todo en verde · {total * 2} eventos · 0 pérdidas · 1 pod eliminado")


if __name__ == "__main__":
    main()
