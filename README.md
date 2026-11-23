# AI Automation Suite

[![Licencia: MIT](https://img.shields.io/badge/licencia-MIT-blue.svg)](LICENSE)
[![n8n](https://img.shields.io/badge/built%20with-n8n-EA4B71.svg)](https://n8n.io)
[![LLM](https://img.shields.io/badge/LLM-compatible%20OpenAI-000000.svg)](#-por-qué-un-llm-mock)
[![Smoke test](https://img.shields.io/badge/smoke%20test-12%2F12%20passing-brightgreen.svg)](#-quickstart-un-comando-sin-api-keys)
[![Sin API keys](https://img.shields.io/badge/corre%20sin-API%20keys-success.svg)](#-por-qué-un-llm-mock)
[![Facturas 30/30](https://img.shields.io/badge/facturas-30%2F30-brightgreen.svg)](case/invoiceflow.html)
[![WhatsApp 40/40](https://img.shields.io/badge/whatsapp-40%2F40-brightgreen.svg)](case/replydesk.html)
[![Leads 30/30](https://img.shields.io/badge/leads-30%2F30-brightgreen.svg)](case/leadscore.html)
[![Reportes 30/30](https://img.shields.io/badge/reportes-30%2F30-brightgreen.svg)](case/reportbot.html)

**[Portfolio](https://fperezdev.github.io/) · [Demo en vivo](https://ai.fperez.top/) · [Caso FlowWatch](apps/flowwatch)**

<sub>English summary: four production-ready automation modules on n8n + any OpenAI-compatible
LLM — WhatsApp/webchat assistant with human handoff, PDF invoice extraction with validation,
lead capture & scoring, and monthly sales reports. Runs with one command and no API keys
(deterministic mock LLM included); each module ships its own golden set and a reproducible
evaluation.</sub>


### Automatización con IA para PyMEs — de punta a punta

Cuatro módulos de automatización **listos para producción**, construidos sobre
[**n8n**](https://n8n.io) + un **LLM** (cualquier endpoint compatible con OpenAI).

**Caso de referencia:** *Clínica Dental Sonrisa Ñuñoa* — una clínica dental que
hoy atiende todo a mano. Los 4 módulos son la suite completa que le armé.

> ⚡ Corre entero con **un comando** y **sin API keys**: el repo trae un **LLM mock
> determinista**. Para usar un modelo real (DeepSeek, OpenAI, Groq, Ollama…), cambiás
> una URL. Nada de dependencias externas.

---

## 🧩 Piezas productizadas

Cada pieza se entrega con base de datos, estados explícitos, panel operable y **calidad medida**
(no "funciona en mi máquina": un set de preguntas y un número publicado).

| Pieza | Qué hace | Estado | Números medidos |
|---|---|---|---|
| **ReplyDesk** | agente de WhatsApp que responde con la información del negocio y deriva a una persona cuando hace falta | funcionando de punta a punta | 40/40 en el set de evaluación · p50 1,6 s · US$ 0,00004 por pregunta · 15/40 derivadas sin gastar tokens |

```bash
make up        # Postgres + API + panel
make seed      # datos de la clínica de referencia
make panel     # http://localhost:8090
docker compose exec -T api python eval_replydesk.py   # corre el set y guarda el resultado
```

Página de caso con el chat funcionando: [`case/replydesk.html`](case/replydesk.html) · video de 60 s: [`docs/video/replydesk-60s.mp4`](docs/video/replydesk-60s.mp4) · [guion](docs/demo-60s-replydesk.md)

**Cómo decide el agente:** (1) reglas deterministas —urgencia, reclamo, "quiero hablar con una
persona", temas administrativos— que derivan sin gastar tokens; (2) si la conversación ya está en
recepción, el bot no responde; (3) el modelo, con la base de conocimiento del tenant, devuelve
`{"reply", "handoff", "reason"}`. El webhook verifica la firma HMAC de Meta y deduplica por
`wa_message_id`.

---

## 🦷 El caso de referencia

| Dato | Valor |
|---|---|
| Rubro | Clínica dental (odontología general) |
| Nombre | Clínica Dental Sonrisa Ñuñoa |
| Tamaño | 3 odontólogos + 2 asistentes |
| Ubicación | Santiago, Chile |
| Dolor | WhatsApp a mano todo el día, facturas de insumos tipeadas a planilla, consultas de noche sin responder, cero seguimiento a pacientes nuevos |

**Antes → Después**

| Antes (a mano) | Después (con la suite) |
|---|---|
| Respondían el WhatsApp uno por uno; los mensajes de la noche se perdían | **M1** — asistente 24/7 que responde solo y deriva a una persona cuando corresponde |
| Cada factura de insumos se copiaba a mano a una planilla | **M2** — lee el PDF, valida los totales y registra el gasto solo |
| Las consultas de la web quedaban sin seguimiento | **M3** — las califica y redacta el email de seguimiento |
| El personal preguntaba todo por interno | **M4** — agente de soporte interno con la FAQ del equipo |

> La suite es **genérica**: los 4 módulos sirven para cualquier PyME (retail, servicios,
> salud, gastronomía…). La clínica es solo el ejemplo concreto que uso para demostrarlo.

---

## 🧩 Los 4 módulos

| # | Módulo | Qué hace | Doc |
|---|--------|----------|-----|
| **1** | **Asistente de WhatsApp con RAG** | Canal WhatsApp Cloud API → recuperación por relevancia (TF-IDF) sobre la base de conocimiento del negocio → respuestas **fundamentadas** + derivación a humano | [ver](docs/modulo-01-asistente-whatsapp.md) |
| **2** | **Automatización de facturas** | Sube un PDF → extracción **determinista** de los campos fiscales (sin LLM en el camino crítico) → reglas chilenas (RUT, IVA 19%, cuadre de líneas y total, tope de monto) → cola PASS/REVIEW en el panel con el motivo escrito | [cómo funciona](docs/modulo-02-facturacion.md) · [página de caso](case/invoiceflow.html) · [video 60 s](docs/video/invoiceflow-60s.mp4) |
| **3** | **Captación de pacientes/leads** | Consulta entrante → scoring **determinista** por reglas con nombre (servicio, urgencia, presupuesto, precio, contacto, detalle) → **HOT/WARM/COLD** + próxima acción + dedupe por email/teléfono → cola en el panel | [cómo funciona](docs/modulo-03-captacion.md) · [página de caso](case/leadscore.html) · [video 60 s](docs/video/leadscore-60s.mp4) |
| **4** | **Agente de soporte interno** | Webchat que responde con los datos del negocio y **deriva a una persona** con el transcript completo cuando debe | [cómo funciona](docs/modulo-04-soporte.md) · [página de caso](case/replydesk.html) · [video 60 s](docs/video/replydesk-60s.mp4) |
| **5** | **Reportes de ventas** | Sube el CSV del negocio → totales, comparación contra el período anterior, ventas por día y por categoría, calculados **sin LLM** → resumen escrito donde cada cifra sale de una cuenta del archivo, panel y `.md` descargable | [cómo funciona](docs/modulo-05-reportes.md) · [página de caso](case/reportbot.html) · [video 60 s](docs/video/reportbot-60s.mp4) |

El **módulo 1 es la pieza estrella**: es el que corre sobre **WhatsApp real** con la
Cloud API oficial de Meta y el único con **RAG** (respuestas ancladas a una base de
conocimiento, sin inventar).

---

## 🏗️ Arquitectura

![Arquitectura de la suite](assets/arquitectura.svg)

```
   Paciente / Cliente / Personal
   │  WhatsApp        │  Web (form / upload / chat)
   ▼                  ▼
 ┌──────────────────────────────────────────────┐
 │                    n8n                        │
 │  M1 asistente WhatsApp (RAG)                  │
 │  M2 facturas       M3 captación   M4 soporte  │
 │      │                  │              │      │
 │  webhooks · Code nodes · reglas · Data Tables │
 └───────────────┬──────────────────────────────┘
                 │  messages → choices[0].message.content
                 ▼
      ┌─────────────────────────┐
      │  Endpoint LLM           │
      │  (compatible OpenAI)    │   mock local · o DeepSeek/OpenAI/Groq/Ollama
      └─────────────────────────┘
```

**RAG sin vector DB:** el módulo 1 recupera con **TF-IDF + similitud coseno** en un
Code node (exacto y sin dependencias para bases chicas; se cambia por embeddings +
pgvector/Chroma cuando la base crece). El LLM **redacta**, pero el contenido lo aporta
la base de conocimiento: si algo no está, no lo inventa y deriva.

---

## 🚀 Quickstart (un comando, sin API keys)

```bash
make up      # levanta n8n (http://localhost:5688) + el LLM mock
make demo    # maneja los workflows por HTTP real y verifica los resultados
make ui      # imprime las URLs para abrir en el navegador
make down    # apaga todo
```

`make demo` corre el smoke test end-to-end (12 chequeos sobre HTTP real, sin keys):

```
01 invoice automation (multipart PDF upload, binary field 'data')
  PASS  invoice_001.pdf -> status PASS
  PASS  invoice_001.pdf -> extracted the printed total
  PASS  invoice_003.pdf -> status REVIEW (deliberate total mismatch caught)
  PASS  invoice_003.pdf -> transcribes the printed (wrong) total
  PASS  invoice_003.pdf -> reports which check failed

02 lead generation & scoring
  PASS  hot lead -> tier HOT
  PASS  hot lead -> no phone call proposed
  PASS  vague lead -> tier COLD

03 AI support agent (webchat + human handoff)
  PASS  price question -> answered without handoff
  PASS  price question -> uses the documented price
  PASS  refund request -> handoff true
  PASS  refund request -> escalation reason logged

✅ all 12 checks passed
```

El **módulo 1** (WhatsApp) trae su propia suite de 3 conversaciones:
`python scripts/run_whatsapp_tests.py`.

Después abrí `http://localhost:5688` (la primera vez te pide crear el usuario local,
queda en tu máquina) y probá cada módulo desde las páginas que sirven los workflows:

| Módulo | Página |
|---|---|
| M1 asistente WhatsApp | `http://localhost:5688/webhook/whatsapp-dental` |
| M2 facturas | `http://localhost:5688/webhook/doc-automation` |
| M3 captación | `http://localhost:5688/webhook/lead-gen` |
| M4 soporte | `http://localhost:5688/webhook/support-agent` |

### ¿Por qué un LLM *mock*?

Los workflows hablan con **cualquier endpoint compatible con OpenAI**. El repo trae un
stand-in determinista ([`scripts/mock_llm.py`](scripts/mock_llm.py), solo stdlib) que
responde con reglas en vez de un modelo. Así todo corre **offline, en segundos, gratis
y sin keys** — y como es determinista, el smoke test es **confiable, no flaky**.
Para usar un modelo real: cambiá `LLM_HOST` en `docker-compose.yml` (o la URL del nodo
`LLM` en la UI).

---

## 🔌 Cómo se adapta a tu negocio

Los 4 módulos son genéricos. Lo que cambia por cliente:

| Módulo | Qué se personaliza |
|---|---|
| **1 · Asistente** | La **base de conocimiento** (FAQ) y el tono del prompt. El canal sigue siendo WhatsApp. |
| **2 · Facturas** | Los formatos de documento y las **reglas de validación** (JS) + el destino del ledger (Sheets, ERP…). |
| **3 · Captación** | El **criterio de calificación** y el email de seguimiento. |
| **4 · Soporte** | Los **datos del negocio** y las reglas de derivación (en el prompt). |

Adapters de producción en cada doc: cambiar la n8n Data Table por Google Sheets /
Airtable / Postgres / CRM, el upload por un trigger de IMAP/Drive, etc.

---

## 🧰 Stack y qué demuestra

- **n8n**: webhooks (GET+POST), Code nodes, Data Tables, IF, HTTP Request, respondToWebhook.
- **RAG**: TF-IDF + coseno, chunking, grounding y trazabilidad de fuentes (`[RAG: …]`).
- **LLM**: salida JSON estructurada, prompt engineering, guarda determinista de tono.
- **WhatsApp Cloud API** (Meta): verificación de webhook, recepción/parseo de payloads,
  envío por Graph API, manejo de *status updates* y **handoff humano**.
- **Ingeniería**: Docker Compose, Makefile, **smoke test** reproducible, generadores de
  workflow (los JSON se construyen por script, no a mano).

---

## 📁 Estructura

```
workflows/                 los 4 JSON importables en n8n
docs/                      arquitectura + doc por módulo
modules/                   material y capturas por módulo
  └ 01-asistente-whatsapp/capturas/*
samples/                   facturas de ejemplo + conversaciones (JSON)
scripts/                   mock LLM, smoke test, generadores de workflow
docker-compose.yml         n8n + LLM mock, un comando
Makefile                   up / demo / ui / down
assets/                    diagrama y capturas del proyecto
```

---

## 📸 Capturas

| Módulo | Captura |
|---|---|
| **M1** Asistente WhatsApp | `modules/01-asistente-whatsapp/capturas/` (3 conversaciones + hoja combinada) |
| **M2** Facturas | `assets/capturas/m2-2-report-review.png` (factura con total descuadrado → REVIEW) |
| **M3** Captación | `assets/capturas/m3-1-lead-report.png` (score + tier + borrador) |
| **M4** Soporte | `assets/capturas/m4-1-webchat.png` · `assets/capturas/m4-2-handoff.png` |

![Conversaciones de prueba del asistente WhatsApp](modules/01-asistente-whatsapp/capturas/todas-las-conversaciones.png)

> **Probalo en vivo:** [demo.html](https://fperezdev.github.io/ai-automation-suite/case/demo.html) —
> chat estilo WhatsApp que conversa por HTTP con este mismo flujo (n8n + RAG). El número de
> teléfono del [sitio del caso](https://fperezdev.github.io/ai-automation-suite/case/) es ficticio:
> la demo **no** es WhatsApp.
>
> **Rate limit:** el endpoint público (`https://wa.fperez.top/webhook/whatsapp-dental`) está detrás
> de un proxy local con límites por IP (10/min, 200/día) y un tope global de 90/min
> (`/home/fperez/homelab/scripts/wa-ratelimit-proxy.py`, systemd user `wa-ratelimit-proxy`: cloudflared → proxy → n8n).

## 📄 Licencia

MIT — ver [LICENSE](LICENSE).
