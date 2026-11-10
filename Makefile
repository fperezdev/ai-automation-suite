SHELL := /bin/sh
COMPOSE := docker compose -f docker-compose.yml
N8N_URL ?= http://localhost:5688

.PHONY: help up down logs demo ui ps reset seed panel

help: ## show this help
	@grep -E '^[a-z]+:.*?##' $(MAKEFILE_LIST) | awk -F':.*?## ' '{printf "  %-8s %s\n", $$1, $$2}'

up: ## start n8n + the mock LLM (detached)
	$(COMPOSE) up -d --wait

down: ## stop and remove the containers (keeps the n8n volume)
	$(COMPOSE) down

reset: ## stop everything and wipe the n8n volume (fresh state)
	$(COMPOSE) down -v

logs: ## follow the n8n logs
	$(COMPOSE) logs -f n8n

ps: ## show container status
	$(COMPOSE) ps

ui: ## print the URLs to open
	@echo "n8n UI:           $(N8N_URL)   (first run: create the owner account, it stays local)"
	@echo "M1 asistente:     $(N8N_URL)/webhook/whatsapp-dental"
	@echo "M2 facturacion:   $(N8N_URL)/webhook/doc-automation"
	@echo "M3 captacion:     $(N8N_URL)/webhook/lead-gen"
	@echo "M4 soporte:       $(N8N_URL)/webhook/support-agent"
	@echo "mock LLM:         http://localhost:8780/health"
	@echo "panel:            http://localhost:8090/"
	@echo "API docs:         http://localhost:8090/docs"

seed: ## carga los datos de demostración (clínica) en Postgres
	$(COMPOSE) exec -T api python seed.py

panel: ## muestra la URL del panel de operación
	@echo "panel:   http://localhost:8090/   (datos demo: make seed)"

demo: ## run the end-to-end smoke test against the running stack
	N8N_URL=$(N8N_URL) ./scripts/smoke_test.sh

# --- FlowWatch (monitoreo de automatizaciones) -------------------------------
FW_COMPOSE := docker compose -f docker/flowwatch.yml
FW_DIR := apps/flowwatch
FW_ENV := MONGO_URI=mongodb://127.0.0.1:27018 REDIS_ADDR=127.0.0.1:6380

.PHONY: fw-deps fw-run fw-test fw-smoke fw-golden fw-eval fw-down fw-panel-deps fw-panel-build fw-panel-run

fw-deps: ## levanta mongo y redis de FlowWatch (27018 / 6380)
	$(FW_COMPOSE) up -d --wait

fw-run: ## corre ingestor + worker de FlowWatch en :8095
	cd $(FW_DIR) && $(FW_ENV) go run ./cmd/flowwatch all

fw-test: ## tests deterministas de FlowWatch
	cd $(FW_DIR) && go test ./...

fw-smoke: ## 1.000 eventos sintéticos, idempotencia y summaries
	cd $(FW_DIR) && $(FW_ENV) RATE_MAX=100000 python3 scripts/fw_smoke.py

fw-golden: ## regenera el set dorado de 30 casos (samples/golden.json)
	cd $(FW_DIR) && python3 scripts/make_golden.py

fw-eval: ## corre los 30 casos del set dorado contra el API y compara expectativas
	cd $(FW_DIR) && python3 scripts/fw_eval.py

fw-panel-deps: ## instala dependencias del panel Next.js
	cd $(FW_DIR)/panel && npm install --no-audit --no-fund

fw-panel-build: ## compila el panel Next.js
	cd $(FW_DIR)/panel && npm run build

fw-panel-run: ## sirve el panel en :3100 contra el API en :8095
	cd $(FW_DIR)/panel && FLOWWATCH_API=http://127.0.0.1:8095 npm run start

fw-down: ## apaga mongo y redis de FlowWatch (conserva volúmenes)
	$(FW_COMPOSE) down

K3D ?= /home/fperez/bin/k3d
KUBECTL ?= /home/fperez/bin/kubectl

k3d-images: ## compila las imagenes de FlowWatch y del panel
	docker build -t flowwatch:0.1.0 $(FW_DIR)
	docker build -t flowwatch-panel:0.1.0 $(FW_DIR)/panel

k3d-up: k3d-images ## crea el cluster k3d y despliega FlowWatch (:8196 API, :3101 panel)
	$(K3D) cluster create flowwatch --servers 1 --agents 0 \
		--k3s-arg "--disable=traefik@server:0" \
		-p "8196:30080@server:0" -p "3101:30081@server:0" --wait
	$(K3D) image import flowwatch:0.1.0 flowwatch-panel:0.1.0 -c flowwatch
	$(KUBECTL) apply -f k8s/flowwatch.yaml
	$(KUBECTL) -n flowwatch rollout status deploy/mongo --timeout=180s
	$(KUBECTL) -n flowwatch rollout status deploy/flowwatch --timeout=180s
	$(KUBECTL) -n flowwatch rollout status deploy/panel --timeout=180s

k3d-test: ## prueba de caida de un pod de FlowWatch
	cd $(FW_DIR) && python3 scripts/k3d_kill_test.py

k3d-test-hard: ## borra todos los pods de FlowWatch durante la carga
	cd $(FW_DIR) && python3 scripts/k3d_kill_test.py --hard --cleanup

k3d-down: ## borra el cluster k3d (y sus volumenes)
	$(K3D) cluster delete flowwatch
