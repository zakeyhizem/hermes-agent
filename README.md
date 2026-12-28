# Orvio AI (Hermes Agent)

**Autonomous Enterprise Database & Operations AI Agent built in Go**

[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Multi-DB](https://img.shields.io/badge/Databases-SQL%20Server%20%7C%20PostgreSQL%20%7C%20MySQL%20%7C%20Oracle%20%7C%20SQLite-2563EB)](#multi-engine-database-intelligence)
[![Multi-LLM](https://img.shields.io/badge/LLM-Gemini%20%7C%20OpenAI%20%7C%20Ollama%20%7C%20LM%20Studio-7C3AED)](#decoupled-multi-provider-llm--local-privacy)
[![Bilingual](https://img.shields.io/badge/UI-English%20(LTR)%20%2F%20Arabic%20(RTL)-10B981)](#bilingual-dashboard--native-desktop-app)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue)](./LICENSE)
[![Commercial License](https://img.shields.io/badge/Commercial%20License-Available-0EA5E9)](#license--commercial-support)

Orvio AI is a self-hosted autonomous enterprise agent that connects directly to live ERP/business databases, discovers schemas automatically, answers complex operational and financial questions in natural language, communicates over **WhatsApp**, **Telegram**, and **Real-Time Voice**, executes scheduled monitoring workflows, and renders interactive KPI dashboards, charts, PDFs, and Excel reports.

---

## Key Capabilities

### Multi-Engine Database Intelligence
- Connects to **SQL Server**, **PostgreSQL**, **MySQL / MariaDB**, **Oracle**, and **SQLite** with engine-aware SQL dialect guidance.
- Automated background schema discovery and semantic table indexing persisted in local SQLite memory (`internal/database/introspector.go`).
- **Strict Read-Only SQL Guard** (`internal/database/sql_guard.go`): blocks destructive and write statements (`INSERT`, `UPDATE`, `DELETE`, `DROP`, `ALTER`, `TRUNCATE`, `EXEC`, etc.) by default with explicit admin acknowledgment required to unlock write mode.
- **Self-Learning Knowledge Base**: stores accounting rules, table relationships, and verified SQL patterns discovered during conversations or added manually.

### Decoupled Multi-Provider LLM & Local Privacy
- Switch primary chat providers freely between **Google Gemini**, **OpenAI**, **OpenRouter / OpenAI-compatible endpoints**, **Ollama**, and **LM Studio**.
- **Isolated Auxiliary Key**: keep Google Gemini auxiliary services (**Decision 2** routing/classification, **Embedding 2** semantic search, **Live Voice**, and WhatsApp audio transcription/TTS) running alongside another chat provider—or leave the Google key empty with **Ollama / LM Studio** for 100% air-gapped local privacy.
- **Gemini Decision 2** fast intent routing and automatic escalation to a stronger reasoning model for complex multi-step analytics.

### Real-Time Voice & Omnichannel Operations
- **Gemini Live Voice Engine** (`internal/server/voice_live.go`, `web/assets/voice_live.js`): bidirectional WebSocket PCM audio streaming with live transcript, mute/interrupt controls, inline waveform visualizer, and shared agent database tool access.
- **WhatsApp Integration** (`whatsmeow`): QR pairing, contact whitelist personalization, inbound message debouncing/batching, quoted-reply context forwarding, and voice note transcription + TTS reply modes (`auto` / `voice` / `text`).
- **Telegram Bot API**: polling-based command and report delivery channel.
- **Proactive Cron Scheduler** (`internal/scheduler/cron_manager.go`): automated periodic queries and executive reports pushed to WhatsApp or Telegram.

### Autonomous Debt Follow-Up & Reconciliation Engine
- End-to-end accounts receivable workflow (`internal/debt/manager.go`, `internal/memory/debt_store.go`):
  1. Discovers customer balances and contact numbers from the connected ERP database.
  2. Prepares a **draft campaign** for manager review (zero messages sent before approval).
  3. On approval, schedules daily WhatsApp follow-ups using the configured company and employee persona.
  4. Batches rapid customer replies, classifies outcomes (`promised_to_pay`, `statement_requested`, `disputed`, `paid`), automatically halts follow-ups upon promise-to-pay, and sends consolidated manager escalation reports.
  5. Isolates debtor conversations into dedicated campaign chat logs separate from admin chats.

### Generative UI, Reports & Exports
- Renders interactive smart UI cards, KPI tiles, action buttons, and custom reply inputs directly inside the chat stream.
- Inline **Chart.js** charts (bar, line, pie, doughnut) generated from live SQL results.
- Native **Excel (`.xlsx`)** and **PDF** report exports (`internal/exporter/`) with an in-app document preview modal and drawing/annotation canvas.

### Bilingual Dashboard & Native Desktop App
- **English (LTR) by default** with an instant **Arabic (RTL)** toggle on both the sign-in screen and the main dashboard header (`web/assets/i18n.js`).
- Single-binary embedded web dashboard (`//go:embed`) with Dark/Light themes, responsive mobile layout, resizable sidebar, and Demo Mode masking for non-admin users.
- Optional standalone **Windows Desktop wrapper** (`cmd/hermes-desktop`) built with Microsoft Edge WebView2 (`go-webview2`).

---

## Architecture

```mermaid
flowchart TD
    UI["Bilingual Web Dashboard (EN/AR)<br/>or Windows WebView2 Desktop"] --> HTTP["Go HTTP & WebSocket Server"]
    WA["WhatsApp (whatsmeow)<br/>Text & Voice Notes"] --> Router["Channel Router &<br/>Message Batcher"]
    TG["Telegram Bot API"] --> Router
    Voice["Gemini Live Voice<br/>(Bidirectional PCM WS)"] --> Agent["Autonomous AI Agent Core"]
    HTTP --> Agent
    Router --> Debt["Debt Follow-Up &<br/>Reconciliation Manager"]
    Router --> Agent
    Debt --> Agent
    Cron["Cron Scheduler"] --> Agent

    Agent --> LLM["Multi-Provider LLM Layer<br/>(Gemini / OpenAI / Ollama / LM Studio)"]
    Agent --> Dec["Decision Router &<br/>Reply Classifier"]
    Agent --> Guard["Read-Only SQL Guard &<br/>Dialect Guide"]
    Guard --> ERP[("Enterprise Databases<br/>SQL Server | Postgres | MySQL | Oracle | SQLite")]
    Agent --> Mem[("Local SQLite Store<br/>Users | Chats | Schema Memory | Rules | Campaigns")]
    Agent --> Exp["Report Exporter<br/>(Excel XLSX / PDF / Chart.js)"]
```

---

## Tech Stack

| Layer | Technology |
|---|---|
| Backend & Runtime | Go 1.22+, `net/http`, Gorilla WebSocket |
| Embedded Storage | SQLite (`modernc.org/sqlite`, pure Go, no CGO required) |
| Enterprise DB Drivers | SQL Server, PostgreSQL, MySQL/MariaDB, Oracle, SQLite |
| AI & Voice | OpenAI-compatible REST APIs, Google Gemini (Chat, Decision, Embedding, Live WS), Ollama, LM Studio |
| Messaging Channels | WhatsApp (`go.mau.fi/whatsmeow`), Telegram Bot API |
| Frontend UI | Tailwind CSS, Alpine.js, Marked.js, Chart.js, SheetJS (`xlsx`), Custom EN/AR i18n Engine |
| Desktop Shell | Microsoft Edge WebView2 (`github.com/jchv/go-webview2`) |
| Exports & Media | Go Excel/CSV export, Python PDF generator (`reportlab`), optional `ffmpeg` Opus encoding |

---

## Project Structure

```text
.
├── cmd/
│   ├── hermes/               # CLI / web server entrypoint
│   └── hermes-desktop/       # Native Windows WebView2 desktop entrypoint & manifest
├── internal/
│   ├── agent/                # Autonomous agent loop, prompts, tools, decision router, media helpers
│   ├── channels/             # WhatsApp, Telegram, message batcher, audio encoder, router, formatter
│   ├── database/             # Multi-DB connection manager, schema introspector, Read-Only SQL Guard
│   ├── debt/                 # Autonomous debt follow-up & reconciliation campaign manager
│   ├── exporter/             # Excel/PDF report generation engine
│   ├── memory/               # Local SQLite store (auth, sessions, schema memory, insights, debt logs)
│   ├── scheduler/            # Proactive cron task scheduler
│   └── server/               # REST API, WebSocket hub, debt handlers, Gemini Live Voice proxy
├── web/
│   ├── assets/
│   │   ├── i18n.js           # Lossless EN (LTR) / AR (RTL) translation engine
│   │   ├── app.js            # Alpine.js dashboard logic, generative UI, charts & settings
│   │   └── voice_live.js     # Browser Web Audio API PCM capture/playback client
│   ├── embed.go              # Embeds web assets into the Go binary
│   └── index.html            # Bilingual enterprise dashboard UI
├── HermesDesktop/            # Windows desktop packaging docs & icon assets
├── .env.example              # Runtime environment variable documentation
├── PRD.md                    # Product Requirements Document
├── README.md                 # Project overview & setup guide
├── run_orvio.bat             # Windows launcher script
└── LICENSE                   # GNU AGPL-3.0 License
```

---

## Quick Start

### Prerequisites
- **Go 1.22+** installed
- Optional: **Python 3** (for RTL PDF report export) and **ffmpeg** (for WhatsApp voice note `.ogg` Opus conversion)
- Optional (Desktop build on Windows): Microsoft Edge **WebView2 Runtime**

### 1. Clone & Run the Web Server

```powershell
git clone https://github.com/zakeyhizem/hermes-agent.git
cd hermes-agent

# Optional: customize initial admin password before first launch
$env:ORVIO_ADMIN_PASSWORD = "your-strong-password"

# Build & run
go build -o hermes.exe ./cmd/hermes
.\hermes.exe
```

On Linux / macOS:
```bash
ORVIO_ADMIN_PASSWORD="your-strong-password" go build -o hermes ./cmd/hermes
./hermes
```

The dashboard starts at `http://localhost:3040` (or the next free port) and opens automatically in your browser. Pass `--no-browser`, `--port`, or `--data-dir` to customize startup behavior.

### 2. Default Local Sign-In & Security Note
When the local SQLite database is empty on first run, a default administrator account is seeded:
- **Username:** `admin`
- **Password:** value of `ORVIO_ADMIN_PASSWORD` (defaults to `admin123` for local development if unset)

> Change the default password immediately from **Settings → Profile Settings** in any shared or networked deployment.

### 3. Build the Native Windows Desktop App

```powershell
go build -ldflags="-H=windowsgui" -o HermesDesktop/Hermes.exe ./cmd/hermes-desktop
```

See [HermesDesktop/README.md](./HermesDesktop/README.md) for packaging and portable deployment details.

### 4. Run Tests

```powershell
go test -count=1 ./internal/...
```

---

## Security Highlights

- **Read-Only SQL Guard** enforced server-side before query execution.
- **bcrypt** password hashing for local user accounts and session authentication.
- **Demo Mode Isolation**: non-admin users can explore the UI while credentials, database config, API keys, and profile edits remain masked and blocked server-side.
- **Secret Masking**: API keys and database credentials are masked in API responses and excluded from logs and version control.
- **Silent Unknown-Sender Drop**: unauthorized WhatsApp numbers outside the whitelist or active debt campaigns are ignored silently.

---

## License & Commercial Support

### Open-Source License (Free)
Orvio AI is **free and open source**, released under the [GNU Affero General Public License v3.0 (AGPL-3.0)](./LICENSE). You are free to use, study, modify, and self-host it under the terms of the AGPL-3.0 license.

### Commercial Licensing & Enterprise Services
For organizations that need options beyond the AGPL-3.0 terms, commercial licensing and professional services are available:
- **Commercial / Dual Licensing:** Use Orvio AI inside proprietary, closed-source, or white-label products without AGPL-3.0 copyleft obligations.
- **Deployment & Integration:** On-premise or private-cloud installation, ERP/database onboarding, security hardening, and WhatsApp/Telegram channel setup.
- **Custom Workflows & Support:** Tailored AI agents, custom reporting pipelines, training, and dedicated enterprise support.

### Contact
For commercial licensing, deployment, or enterprise support inquiries, please reach out directly:
- **Email:** [zakemq@gmail.com](mailto:zakemq@gmail.com)
- **GitHub:** [@zakeyhizem](https://github.com/zakeyhizem)
