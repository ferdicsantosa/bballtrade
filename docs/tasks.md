# NBA Trade Simulator (`bballtrade`) — Implementation Tasks

This checklist breaks [spec.md](../spec.md) and [design.md](./design.md) into small, verifiable vertical slices.

> **Execution Strategy**: **Phases 1–8 are 100% Local-First** (built, seeded, and verified on your local machine using local PostgreSQL, local Turnstile test keys, and local Docker Compose). **Phase 9** covers hardening and deploying the verified app to production for your portfolio.

---

## Phase 1: Project Scaffold, Infrastructure & Database
- [x] Initialize Go module (`backend/go.mod`) with clean DDD folder structure (`cmd/`, `internal/domain`, `internal/application`, `internal/infrastructure`, `pkg/toolspec`).
- [x] Add `docker-compose.yml` (PostgreSQL 16 + backend + frontend), `.env.example`, and root `Makefile` (`dev`, `seed`, `import-csv`, `test`, `swagger`, `docker-up`).
- [x] Write SQL migrations for `teams`, `players`, and `historical_trades` tables (`internal/infrastructure/persistence/postgres/migrations/`).
- [x] Implement PostgreSQL connection pool (`pgx/v5`) and config loader (`internal/infrastructure/config/config.go`).

## Phase 2: Curated Seed Data & Free CSV Importer
- [x] Create `backend/data/teams.json` (all 30 NBA teams with conferences, divisions, official colors, team directions).
- [x] Create `backend/data/players.json` (curated rosters across all 30 NBA teams with realistic salaries, contract years, stats, market values, and potential tiers).
- [x] Create `backend/data/historical_trades.json` (15–20 real NBA benchmark trades across superstar, all-star, starter, and salary-dump tiers).
- [x] Implement `backend/cmd/seed/main.go` (idempotent PostgreSQL seeder).
- [x] Implement `backend/cmd/importcsv/main.go` (Basketball-Reference Per-Game Stats + Contracts CSV merger & DB/JSON importer with unit tests).

## Phase 3: Domain Layer & Salary Cap Engine
- [x] Define pure domain entities (`Team`, `Player`, `HistoricalTrade`, `DraftPick`, `TradeProposal`, `SalaryCheckResult`) and repository interfaces in `internal/domain/`.
- [x] Implement `internal/domain/service/salary_cap.go`:
  - Compute current and post-trade team payrolls.
  - Detect Salary Cap (\$140.6M), Luxury Tax (\$170.8M), and First Apron (\$178.1M) warnings.
  - Enforce simplified `125% + $250K` salary matching check and calculate exact filler salary gap.
- [x] Write comprehensive unit tests for `salary_cap.go` (under-cap, over-cap valid, over-cap invalid, luxury tax/apron warnings).

## Phase 4: Persistence Repositories & Read-Only Roster API
- [x] Implement PostgreSQL repositories (`team_repo.go`, `player_repo.go`, `historical_trade_repo.go`).
- [x] Implement roster use cases (`ListTeams` with computed payroll/cap status, `ListPlayers`).
- [x] Build `chi` HTTP router, CORS middleware, health/ready endpoints, and read-only roster handlers (`GET /v1/teams`, `GET /v1/teams/{id}/players`, `GET /v1/players`).

## Phase 5: Multi-Layer Anti-Bot Security
- [x] Implement server-side SVG/visual CAPTCHA generator & one-time store (`internal/infrastructure/security/captcha.go`).
- [x] Implement Cloudflare Turnstile verifier (`internal/infrastructure/security/turnstile.go`, with local dev test-key support).
- [x] Implement HMAC-SHA256 signed `HttpOnly` verification cookie (`bball_verified`, 30m TTL) and honeypot check (`GET /v1/security/captcha`, `POST /v1/security/verify`, `GET /v1/security/status`).
- [x] Implement per-IP token-bucket rate limiter middleware (separate stricter bucket for AI endpoints vs. read endpoints) and `RequireVerifiedHuman` middleware.
- [x] Write unit tests for CAPTCHA verification, signed cookies, and rate limiting.

## Phase 6: Google Gemini LLM Client & Trade Use Cases
- [x] Create `backend/pkg/toolspec/openai_format.go` and `internal/application/port/llm_provider.go`.
- [x] Implement OpenAI-compatible HTTP client (`internal/infrastructure/llm/openai/client.go`) targeting Google Gemini (`https://generativelanguage.googleapis.com/v1beta/openai/chat/completions`) with structured JSON output parsing.
- [x] Implement the 3 AI trade use cases with historical trade comp injection + deterministic salary math:
  - `FindTargetTradesUseCase` (`POST /v1/trades/find-by-target` — Mode 1a)
  - `FindOfferTradesUseCase` (`POST /v1/trades/find-by-offer` — Mode 1b, including "AI Suggest Best Fits")
  - `EvaluateTradeUseCase` (`POST /v1/trades/evaluate` — Mode 2, with fairness score, verdict, filler players & draft pick recommendations)
- [ ] Add Swagger annotations and generate `docs/swagger.{json,yaml}`.
- [x] Write unit tests for trade use cases using a mocked `LLMProvider`.

## Phase 7: Portfolio-Grade Frontend (Next.js + Tailwind CSS)
- [x] Scaffold Next.js (App Router + TypeScript + Tailwind CSS) in `frontend/` with sleek dark-mode sports analytics theme.
- [x] Build typed API client (`frontend/src/lib/api.ts`) with cookie credentials support.
- [x] Build `VerificationGate.tsx` modal (Cloudflare Turnstile widget + interactive SVG CAPTCHA input + honeypot field).
- [x] Build top navigation bar with global **"My Team"** selector and human verification status badge.
- [x] Build Mode 1a (**Target a Player**), Mode 1b (**Shop My Player**), and Mode 2 (**Trade Machine**) interactive workspaces with searchable player cards and live `SalaryCapBar.tsx` gauges & warning badges.
- [x] Build `TradeResultCard.tsx` displaying the visual fairness balance meter, recommended draft picks / filler players, GM reasoning, and comparable historical trades.

## Phase 8: Local Verification, Dockerization & Documentation
- [x] Create multi-stage `backend/Dockerfile` and `frontend/Dockerfile` and update `docker-compose.yml` for full-stack local parity.
- [x] Run backend unit tests (`go test -race ./...`) and frontend production build (`npm run build`).
- [ ] End-to-end local smoke test: add your Gemini API key in `.env`, run `make docker-up && make seed`, pass Turnstile + SVG CAPTCHA gate, and test Mode 1a, Mode 1b, and Mode 2 in the browser.
- [x] Write a clean, portfolio-ready `README.md` with architecture diagram, local setup instructions, CSV import guide, and deployment notes.

## Phase 9: Production Deployment & Observability (Completed)
- [x] Configure production security flags: `COOKIE_SECURE=true`, `COOKIE_SAMESITE=None`, strict `CORS_ALLOWED_ORIGINS`, `TRUST_PROXY_HEADERS=true`, `VIP_PASSCODE`, and real Cloudflare Turnstile domain keys.
- [x] Provision production PostgreSQL on **Neon** and seed all 30 teams, 531 live ESPN players, and 27 historical trades.
- [x] Deploy Go backend to **Google Cloud Run (`us-central1`, Always Free tier)** and verify `/health` and `/ready` over HTTPS.
- [x] Deploy Next.js frontend to **Vercel** (`https://bballtrade.vercel.app`) pointing `NEXT_PUBLIC_API_URL` to Cloud Run.
- [x] Upgrade backend logging to Google Cloud Logging-compatible structured JSON (`severity`/`message`, `RequestLogger`, Turnstile & Trade error logs) and add production screenshots to `README.md`.

## Phase 10: v2 Features (Spec-Driven Development — Completed)
- [x] **10a. GitHub Actions CI**: Add `.github/workflows/ci.yml` running `go vet ./...`, `go test -race -count=1 ./...`, and `frontend` `npm run build` on push/PR to `main` (no auto-sync cron).
- [x] **10b. Second Apron CBA Rules (`$188.931M`)**:
  - Add `SecondApronUSD` (`SECOND_APRON_USD`, default `188_931_000`) to config, `SalaryCapService`, and `SalaryCapBar` UI.
  - Enforce **100% outgoing matching** (zero 125% + \$250K cushion) and **no salary aggregation** for teams over the Second Apron, with full unit tests.
- [x] **10c. Compact Stateless Shareable Trade Links**:
  - Implement compact `?t=` encoder/decoder (`frontend/src/lib/shareLink.ts`, ~70–120 chars, zero DB writes / zero paid shortener).
  - Add **Copy trade link** button in Mode 2 and automatic trade hydration from URL on page load.
- [x] **10d. Unlimited Multi-Team Trade Machine (2 to 30 NBA Teams)**:
  - Generalize `SalaryCapService` with `EvaluateMultiTeamTrade` (any number of unique teams `2 <= N <= 30`, per-team outgoing/incoming + Second Apron checks + unit tests).
  - Extend `POST /v1/trades/evaluate` DTO & `TradeUseCase` to accept N teams (`2 <= N <= 30`) with per-asset destinations (`to_team_id`), smart bench-filler pruning (so even 7-team blockbusters stay ~1.5–2k input tokens), and per-team `team_grades[]` (`A+`–`F`) when `teams.length > 2` (while keeping the 0–100 meter for 2-team trades).
  - Update Mode 2 UI with **+ Add team** (unlimited unique teams up to all 30), per-player/pick destination selector when 3+ teams are active, compact multi-team salary delta strip, and a multi-team grade report card.

