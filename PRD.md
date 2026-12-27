# Product Requirements Document (PRD) — Orvio AI (Hermes Agent)

## 1. Product Vision
**Orvio AI** is a self-hosted autonomous enterprise AI agent engineered to transform raw operational and ERP databases into conversational, actionable intelligence across web, desktop, voice, WhatsApp, and Telegram—with strong SQL safety guardrails and full data-privacy flexibility (cloud LLMs or 100% local Ollama/LM Studio models).

## 2. Target Users
- **Executives & Business Owners**: Instant KPIs, daily scheduled summaries, and executive oversight reports via WhatsApp/Telegram.
- **Finance & Collections Teams**: Natural-language ledger lookups, account statements, Excel/PDF exports, and automated daily accounts receivable follow-ups.
- **Operations & IT Teams**: Automated schema discovery, read-only database safety enforcement, multi-user access control, and local-first deployment.
- **Demo Prospects**: Safe, read-only **Demo Mode** allowing prospective customers to preview the interface while protecting live credentials and settings.

## 3. Core Functional Requirements

### 3.1 Multi-Engine Database Connectivity & Discovery
- Support **SQL Server**, **PostgreSQL**, **MySQL/MariaDB**, **Oracle**, and **SQLite**.
- Automatically introspect tables, views, and column definitions on connection save without duplicating work for previously indexed databases.
- Persist semantic table summaries and user-editable descriptions in local SQLite memory.
- Provide engine-specific SQL dialect guidance (`TOP` vs `LIMIT` vs `FETCH FIRST`, Unicode string prefixes, catalog table names).

### 3.2 Safety & Governance
- **Read-Only SQL Guard** enabled by default, rejecting write/DDL operations server-side.
- Disabling Read-Only mode requires explicit acknowledgment in an in-app security confirmation dialog.
- Role-based access control (`admin` vs `user`): non-admins run in protected **Demo Mode** with masked settings and disabled mutation actions.
- API keys stored locally and masked in REST responses.

### 3.3 Decoupled Multi-Provider AI Architecture
- Configurable primary chat provider: **Google Gemini**, **OpenAI**, **Ollama**, **LM Studio**, or any **OpenAI-compatible endpoint**.
- Independent optional Google auxiliary key for **Gemini Decision 2** (fast intent routing & debtor reply classification), **Gemini Embedding 2** (semantic search), **Gemini Live Voice**, and WhatsApp audio transcription/TTS.
- Full local privacy mode when using Ollama/LM Studio with the auxiliary Google key left blank.

### 3.4 Real-Time Voice & Omnichannel Messaging
- Bidirectional **Gemini Live Voice** over WebSockets using browser `AudioWorklet` PCM capture and streaming playback, with inline waveform status, mute, interrupt, and automatic chat logging.
- **WhatsApp (`whatsmeow`)** with QR login, contact whitelist, inbound message batching/debouncing, quoted-reply context relay, and configurable reply modes (`auto`, `voice`, `text`).
- **Telegram Bot API** channel for queries and scheduled reports.
- **Silent Rejection**: ignore unsolicited WhatsApp senders not present in the whitelist or active debt campaigns.

### 3.5 Autonomous Debt Follow-Up Campaigns
- Draft-first workflow: discover eligible debtors and balances from the connected ERP database, present summary, and wait for explicit manager approval before sending messages.
- Scheduled daily WhatsApp follow-ups using the configured organization name, employee display name, and job title.
- Automatic classification of debtor replies (`promised_to_pay`, `statement_requested`, `disputed`, `paid`), automatic stopping on promise-to-pay, manager alert notifications, and isolated per-customer conversation logs.

### 3.6 Generative UI, Exports & Reporting
- Render structured smart UI cards (options, buttons, custom input field), inline **Chart.js** visualizations, and tabular data with one-click Excel copy/download.
- Server-side **Excel (`.xlsx`)** and **PDF** report exports with an interactive in-app preview and annotation canvas.

### 3.7 Bilingual Interface & Desktop Packaging
- **English (LTR) default** with instant lossless **Arabic (RTL)** toggle (`web/assets/i18n.js`) persisting user preference in `localStorage`.
- Logical CSS layout (`start`/`end`/`border-e`/`text-start`) supporting both LTR and RTL cleanly on desktop and mobile viewports.
- Single embedded Go binary (`cmd/hermes`) and standalone Windows WebView2 desktop executable (`cmd/hermes-desktop`).

## 4. Non-Functional Requirements
- **Zero-CGO Storage**: pure Go SQLite driver (`modernc.org/sqlite`) for portable cross-platform builds.
- **Resilient Startup**: automatic port selection fallback and permanent executable-relative data directory resolution.
- **Testability**: unit tests covering SQL Guard, phone formatting, message batching, quoted replies, debt follow-up rules, decoupled API key resolution, voice config masking, and session querying.
