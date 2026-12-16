# 🏀 bballtrade — AI NBA Trade Simulator & GM Analyzer

A production-oriented, full-stack **AI NBA Trade Simulator** built with a **Clean/DDD Go backend**, **PostgreSQL**, **Google Gemini** (via OpenAI-compatible wire format), and a modern **Next.js + Tailwind CSS** sports-analytics frontend.

**Live Demo:** [https://bballtrade.vercel.app](https://bballtrade.vercel.app)

---

## 📸 Screenshots

### Head-to-Head Trade Machine (Per-Team Goals & Live Salary Cap Bars)
![NBA Trade Machine](docs/screenshots/trade-machine.jpg)

### AI GM Trade Verdict, Cap Analysis & Contract Grades
![AI GM Trade Verdict](docs/screenshots/trade-verdict.jpg)

### Unlimited Multi-Team Trade Machine (2 to 30 Teams, Per-Player Routing & Second Apron)
![Multi-Team Trade Machine](docs/screenshots/multi-team-machine.png)

### Multi-Team AI GM Grades & CBA Apron Verdict
![Multi-Team Trade Verdict](docs/screenshots/multi-team-verdict.jpg)

---

## ✨ Key Features

- **3 Interactive GM Modes**:
  1. **Target a Player (Mode 1a)**: Select your team and a player you want from another team → Gemini generates 3 realistic trade packages from your roster + draft pick adjustments.
  2. **Shop My Player (Mode 1b)**: Select a player from your team to trade away → either pick a specific partner team or let Gemini suggest the **3 best-fit NBA teams** and return packages.
  3. **2-Team & Unlimited Multi-Team Trade Machine (Mode 2)**: Build multi-player + draft pick packages across **2 to 30 NBA teams** with per-team goals (`Win now`, `Rebuild & picks`, `Clear cap space`), per-player/pick destination routing, compact stateless **Shareable Trade Links**, deterministic salary-cap math, 2-team **Fairness Balance Meter** or N-team **A+ to F Trade Grades**, recommended draft picks/filler players, contract grades, and **Historical NBA Trade Benchmarks**.
- **Deterministic NBA Salary Cap & Second Apron Engine (Go)**:
  - Computes real team payrolls from PostgreSQL against the **Salary Cap (\$140.6M)**, **Luxury Tax (\$170.8M)**, **First Apron (\$178.1M)**, and **Second Apron (\$188.9M)**.
  - Enforces **125% + \$250K** matching for standard over-cap teams, plus strict **Second Apron rules** (**100% outgoing matching** and **no salary aggregation**) and exact filler salary gaps (never delegating arithmetic to an LLM).
- **Live 2026–27 NBA Dataset (531 Active Players across 30 Teams)**:
  - Stored locally in PostgreSQL (zero runtime dependency on paid NBA APIs).
  - Includes internal CLI tools to refresh all 30 live NBA rosters/salaries/stats from ESPN (`make sync-espn`) or import free Basketball-Reference CSVs (`make import-csv`).
- **Defense-in-Depth Anti-Bot Security (No User Login Required)**:
  - **100% Read-Only Public DB API** (no public write/admin endpoints to exploit).
  - **Layer 1**: Cloudflare Turnstile server-side verification.
  - **Layer 2**: Server-generated, one-time distorted SVG CAPTCHA.
  - **Layer 3**: HMAC-SHA256 signed `HttpOnly` verification cookie (30m TTL) + Honeypot field + per-IP sliding-window rate limiting (`60 req/min` reads, `10 req/day` AI).

---

## 🏗️ Architecture

```text
bballtrade/
├── .github/workflows/ci.yml    # GitHub Actions CI (Go vet/test -race + Next.js build)
├── spec.md                     # Product specification (SDD)
├── docs/                       # Technical design, phased tasks & screenshots
├── backend/                    # Clean / DDD Go API
│   ├── cmd/
│   │   ├── api/                # HTTP server & explicit DI wiring
│   │   ├── seed/               # Idempotent PostgreSQL seeder
│   │   ├── syncespn/           # Live ESPN NBA roster/salary/stats sync CLI
│   │   └── importcsv/          # Basketball-Reference CSV importer CLI
│   ├── data/                   # teams.json (30), players.json (531), historical_trades.json (27)
│   ├── internal/
│   │   ├── domain/             # Pure entities, repository interfaces, SalaryCapService
│   │   ├── application/        # Ports, DTOs, Roster & AI Trade use cases
│   │   └── infrastructure/     # PostgreSQL (pgx/v5), Gemini OpenAI client, Anti-Bot, chi router
│   └── pkg/toolspec/           # OpenAI/Gemini-compatible tool definitions
├── frontend/                   # Next.js 15 (App Router) + TypeScript + Tailwind CSS
└── docker-compose.yml          # PostgreSQL 16 + full-stack Docker profile
```

---

## 🚀 Quick Start (Local Development)

### 1. Configure Environment
```bash
cp .env.example .env
```
Open `.env` and set your Google AI Studio Gemini API key:
```env
LLM_API_KEY=your-real-gemini-api-key
```
*(Local dev uses Cloudflare Turnstile's official always-pass test keys by default—no Cloudflare account needed locally.)*

### 2. Start PostgreSQL & Seed All 30 NBA Teams (531 Players)
```bash
make docker-up
make seed
```

### 3. Run Backend & Frontend
In terminal 1 (Go API on `:8080`):
```bash
make backend-run
```
In terminal 2 (Next.js UI on `:3000`):
```bash
make frontend-dev
```
Open **http://localhost:3000** in your browser!

### Optional: Run Full Stack via Docker Compose
```bash
docker compose --profile full up --build
```

---

## 🔄 Refreshing NBA Player Data (Internal CLI Only)

### Option A: One-Command Live Sync from ESPN
```bash
make sync-espn
make seed
```

### Option B: Import Free Basketball-Reference CSVs
1. Export Per-Game Stats CSV and Player Contracts CSV from Basketball-Reference.
2. Run:
```bash
make import-csv STATS=data/per_game.csv CONTRACTS=data/contracts.csv
```

---

## 🧪 Running Tests

```bash
# Backend unit tests (Salary Cap Engine, Anti-Bot Security, AI Trade Use Cases, CSV Importer)
make backend-test

# Frontend production typecheck & build
cd frontend && npm run build
```

---

## ☁️ Production Deployment (Phase 9)

See [docs/design.md](./docs/design.md#9-local-first-development--production-deployment-strategy) for the complete deployment guide (Vercel + Render/Fly.io + Neon/Supabase Postgres, or single VPS with Caddy/Cloudflare Tunnel).

---

## 🙌 Acknowledgments & License

- Backend Clean/DDD architecture and OpenAI-compatible LLM client pattern inspired by [`wyuneed/go-agent-api`](https://github.com/wyuneed/go-agent-api).
- Licensed under the [MIT License](./LICENSE).
