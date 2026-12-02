# NBA Trade Simulator (`bballtrade`) — Technical Design Document

## 1. System Architecture

`bballtrade` follows a **Clean / DDD Go backend** (matching the `go-ai-agent-architecture` blueprint) paired with a **Next.js (React + TypeScript + Tailwind CSS) frontend**, backed by **PostgreSQL** and **Google Gemini** via its OpenAI-compatible HTTP endpoint.

```mermaid
flowchart LR
    User["Browser (Next.js + Tailwind UI)"]
    Turnstile["Cloudflare Turnstile"]
    API["Go REST API (chi + DDD)"]
    DB[("PostgreSQL")]
    Gemini["Google Gemini API (/v1beta/openai)"]

    User -->|"1. Turnstile + CAPTCHA Verify"| API
    API -->|"Verify Token"| Turnstile
    User -->|"2. Trade Queries (Signed Gate Cookie)"| API
    API -->|"Teams / Players / Benchmark Trades"| DB
    API -->|"POST /chat/completions (Structured JSON)"| Gemini
```

### Dependency Rule (Backend)
```text
internal/domain  <--  internal/application  <--  internal/infrastructure
```
- **`internal/domain`**: Pure Go entities (`Team`, `Player`, `HistoricalTrade`, `TradeProposal`, `SalaryCheckResult`), domain services (salary cap & 125% matching calculator), and repository interfaces. Zero external dependencies.
- **`internal/application`**: Use cases (`FindTargetTrades`, `FindOfferTrades`, `EvaluateTrade`, `ManagePlayers`, `VerifyHuman`), DTOs, and ports (`port.LLMProvider`, `port.CaptchaVerifier`).
- **`internal/infrastructure`**: PostgreSQL repositories (`pgx/v5`), OpenAI-compatible LLM client (`llm/gemini` / `llm/openai`), Cloudflare Turnstile + built-in CAPTCHA generator/verifier, IP rate limiter middleware, `chi` HTTP handlers, and Swagger docs.
- **`pkg/toolspec`**: Reusable OpenAI-compatible `Tool`, `JSONSchema`, and `ToolCall` types.

---

## 2. Repository Directory Layout

```text
bballtrade/
├── spec.md                              # Product specification
├── docs/
│   ├── design.md                        # This technical design document
│   ├── tasks.md                         # Phased implementation checklist (created after approval)
│   └── swagger.{json,yaml}              # Auto-generated OpenAPI docs
├── backend/                             # Go API service
│   ├── cmd/
│   │   ├── api/main.go                  # Explicit DI wiring & HTTP server
│   │   ├── seed/main.go                 # CLI seeder for teams, players, historical trades
│   │   └── importcsv/main.go            # CLI importer for free Basketball-Reference CSVs
│   ├── internal/
│   │   ├── domain/
│   │   │   ├── entity/                  # team.go, player.go, trade.go, historical_trade.go
│   │   │   ├── service/                 # salary_cap.go (cap warnings & 125% matching math)
│   │   │   └── repository/              # interfaces for team, player, historical_trade
│   │   ├── application/
│   │   │   ├── port/                    # llm_provider.go, bot_verifier.go
│   │   │   ├── dto/                     # request & response structs
│   │   │   └── usecase/
│   │   │       ├── trade/               # evaluate_trade.go, find_target_trades.go, find_offer_trades.go
│   │   │       ├── roster/              # list_teams.go, list_players.go, upsert_player.go
│   │   │       └── security/            # verify_human.go
│   │   └── infrastructure/
│   │       ├── config/                  # env var loader
│   │       ├── llm/openai/              # OpenAI-compatible HTTP client (works with Gemini directly)
│   │       ├── security/                # turnstile.go, captcha.go, session_cookie.go, ratelimit.go
│   │       ├── persistence/postgres/    # pgxpool + repos + SQL migrations
│   │       └── http/                    # router.go, middleware/, handler/
│   ├── pkg/toolspec/                    # OpenAI-compatible tool/schema types
│   ├── data/                            # Curated JSON seed files (teams.json, players.json, historical_trades.json)
│   ├── go.mod
│   └── Dockerfile
├── frontend/                            # Next.js 15 (App Router) + TypeScript + Tailwind CSS
│   ├── src/
│   │   ├── app/                         # layout.tsx, page.tsx
│   │   ├── components/
│   │   │   ├── VerificationGate.tsx     # Turnstile + CAPTCHA modal/gate
│   │   │   ├── TradeModeTabs.tsx        # Mode 1a, Mode 1b, Mode 2 switcher
│   │   │   ├── TeamRosterPicker.tsx     # Team selector + searchable player cards
│   │   │   ├── SalaryCapBar.tsx         # Cap / Luxury Tax / Apron gauge + warning badges
│   │   │   ├── TradeResultCard.tsx      # Fairness meter, pick suggestions, GM analysis
│   │   │   └── AddPlayerModal.tsx       # On-the-fly player creation/edit form
│   │   └── lib/api.ts                   # Typed API client
│   └── Dockerfile
├── docker-compose.yml                   # postgres + migrate + backend + frontend
└── Makefile                             # dev, seed, test, lint, swagger, docker targets
```

---

## 3. PostgreSQL Database Schema

### `teams`
| Column | Type | Notes |
| :--- | :--- | :--- |
| `id` | `SERIAL PRIMARY KEY` | |
| `abbreviation` | `VARCHAR(5) UNIQUE NOT NULL` | e.g., `LAL`, `BOS`, `GSW` |
| `name` | `VARCHAR(100) NOT NULL` | e.g., `Los Angeles Lakers` |
| `conference` | `VARCHAR(10) NOT NULL` | `East` or `West` |
| `division` | `VARCHAR(30) NOT NULL` | e.g., `Pacific` |
| `primary_color` | `VARCHAR(7) NOT NULL` | Hex color for UI badges (e.g., `#552583`) |
| `secondary_color` | `VARCHAR(7) NOT NULL` | Hex color for UI accents |
| `team_direction` | `VARCHAR(20) NOT NULL` | `contender`, `playoff`, `retooling`, `rebuilding` |

### `players`
| Column | Type | Notes |
| :--- | :--- | :--- |
| `id` | `UUID PRIMARY KEY DEFAULT gen_random_uuid()` | |
| `team_id` | `INT NOT NULL REFERENCES teams(id)` | Current NBA team |
| `name` | `VARCHAR(120) NOT NULL` | Full player name |
| `position` | `VARCHAR(10) NOT NULL` | `PG`, `SG`, `SF`, `PF`, `C` |
| `age` | `INT NOT NULL` | |
| `salary_usd` | `BIGINT NOT NULL` | Current season salary in USD (e.g., `47607350`) |
| `contract_years_left` | `INT NOT NULL` | Remaining years including current season |
| `ppg` | `NUMERIC(4,1) NOT NULL DEFAULT 0` | Points per game |
| `rpg` | `NUMERIC(4,1) NOT NULL DEFAULT 0` | Rebounds per game |
| `apg` | `NUMERIC(4,1) NOT NULL DEFAULT 0` | Assists per game |
| `market_value` | `INT NOT NULL CHECK (market_value BETWEEN 1 AND 100)` | Curated baseline trade value (1–100) |
| `potential_tier` | `VARCHAR(20) NOT NULL` | `superstar`, `all_star`, `starter`, `high_upside`, `role_player`, `veteran` |
| `is_custom` | `BOOLEAN NOT NULL DEFAULT FALSE` | `true` if inserted on the fly by a user |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |

### `historical_trades` (AI Benchmark Reference)
| Column | Type | Notes |
| :--- | :--- | :--- |
| `id` | `SERIAL PRIMARY KEY` | |
| `season` | `VARCHAR(10) NOT NULL` | e.g., `2024-25`, `2023-24` |
| `title` | `VARCHAR(150) NOT NULL` | e.g., `Mikal Bridges to Knicks` |
| `tier` | `VARCHAR(30) NOT NULL` | `superstar`, `all_star`, `starter`, `role_player`, `salary_dump` |
| `summary` | `TEXT NOT NULL` | Players & draft picks exchanged |
| `valuation_lesson` | `TEXT NOT NULL` | Short note on why it priced that way (age, contract, picks) |

---

## 3.5 Data Seeding & Free CSV Import Pipeline

1. **Curated Out-of-the-Box Seed (`backend/cmd/seed/main.go`)**:
   - Reads `backend/data/teams.json` (all 30 NBA teams), `backend/data/players.json` (curated starter rosters across all 30 teams), and `backend/data/historical_trades.json` (15–20 benchmark NBA trades) and upserts them idempotently into PostgreSQL via `make seed`.
2. **Basketball-Reference Free CSV Importer (`backend/cmd/importcsv/main.go`)**:
   - Accepts free CSV exports from Basketball-Reference (`--stats=per_game.csv` and `--contracts=contracts.csv`) via `make import-csv`.
   - Normalizes player names and team abbreviations, merges season stats (`PPG`, `RPG`, `APG`, `Age`, `Pos`) with salary and remaining contract years, auto-calculates baseline `market_value` (1–100) and `potential_tier` from production + age, and upserts all ~450 NBA players into PostgreSQL (or exports an updated `players.json`).

---

## 4. Deterministic Salary Cap & Matching Logic (`internal/domain/service/salary_cap.go`)

Before calling Gemini, the backend computes exact numbers in Go (never trusting an LLM with arithmetic):

- **Thresholds** (configurable via env):
  - `SALARY_CAP_USD = 140_588_000` (~\$140.6M)
  - `LUXURY_TAX_USD = 170_814_000` (~\$170.8M)
  - `FIRST_APRON_USD = 178_132_000` (~\$178.1M)
- **Per-Team Calculations**:
  - `current_payroll` = sum of `salary_usd` for all players on the team in PostgreSQL.
  - `post_trade_payroll` = `current_payroll - outgoing_salary + incoming_salary`.
  - **Cap Status**: `under_cap`, `over_cap`, `over_luxury_tax`, or `over_first_apron`.
  - **Simplified Matching Rule**: If `post_trade_payroll > SALARY_CAP_USD`, check `incoming_salary <= (outgoing_salary * 1.25) + 250_000`.
  - **Warnings Array**: Emits human-readable warnings (e.g., `"LAL exceeds the Luxury Tax ($170.8M) after this trade"` or `"Incoming salary ($42.0M) exceeds 125% + $250K of outgoing salary ($30.0M); add ~$3.4M in filler salary"`).

---

## 5. LLM Integration (Google Gemini via OpenAI-Compatible API)

### Configuration
```env
LLM_BASE_URL=https://generativelanguage.googleapis.com/v1beta/openai
LLM_API_KEY=<GEMINI_API_KEY>
LLM_DEFAULT_MODEL=gemini-2.5-flash
```

### How Prompts & Structured Outputs Work
- The Go client (`internal/infrastructure/llm/openai/client.go`) calls `POST {LLM_BASE_URL}/chat/completions` with `response_format: { "type": "json_object" }` (or standard JSON schema instructions) so Gemini always returns valid, strongly typed JSON that unmarshals into Go DTOs.
- **Context injected per request**:
  1. **System Prompt**: NBA Front Office GM persona with clear valuation rubric (contract efficiency, age/potential curve, current production, team direction, draft pick valuation: unprotected 1st > protected 1st > 2nd round picks).
  2. **Deterministic Salary Report**: Pre-calculated team payrolls, cap warnings, and exact salary gap (if any) from `salary_cap.go`.
  3. **Roster Context**: Relevant players from PostgreSQL (for Mode 1a/1b, filtered to realistic salary/value candidates so prompts stay fast and token-efficient).
  4. **Historical Trade Comps**: 4–6 relevant rows fetched from `historical_trades` matching the headline player's `potential_tier`.

---

## 6. Multi-Layer Anti-Bot Architecture

```mermaid
sequenceDiagram
    participant U as Browser
    participant API as Go Backend
    participant CF as Cloudflare Turnstile

    U->>API: GET /v1/security/captcha
    API-->>U: { captcha_id, challenge_svg_or_math, expires_at }
    Note over U: User completes Turnstile widget + CAPTCHA answer
    U->>API: POST /v1/security/verify { turnstile_token, captcha_id, captcha_answer, honeypot }
    API->>CF: POST /turnstile/v0/siteverify
    CF-->>API: { success: true }
    API->>API: Validate CAPTCHA answer + empty honeypot
    API-->>U: Set-Cookie: bball_verified=<HMAC-signed-token> (HttpOnly, SameSite=Lax, 30m TTL)
    U->>API: POST /v1/trades/evaluate (Cookie + IP Rate Limit check)
    API-->>U: 200 OK (AI Trade Evaluation)
```

### Protection Details
1. **Layer 1 — Cloudflare Turnstile**: Configured via `TURNSTILE_SECRET_KEY` (and `NEXT_PUBLIC_TURNSTILE_SITE_KEY` on frontend). Supports Cloudflare's official always-pass test keys in local development.
2. **Layer 2 — Server-Side CAPTCHA**: Go generates a clean SVG/visual distortion CAPTCHA (e.g., 5-character alphanumeric or simple arithmetic image) stored in-memory with a 5-minute TTL and one-time use (prevents replay attacks).
3. **Layer 3 — Signed Verification Cookie + Honeypot + Per-IP Rate Limiter**:
   - Passing both checks issues an HMAC-SHA256 signed `HttpOnly` cookie (`bball_verified`, 30-minute TTL).
   - Protected routes (`POST /v1/trades/*`, `POST /v1/players`, `PUT /v1/players/{id}`) require a valid `bball_verified` cookie.
   - All routes pass through a Go **per-IP token-bucket rate limiter** (e.g., `15 req/hour` on AI endpoints, `60 req/min` on read endpoints) respecting `X-Forwarded-For` / `CF-Connecting-IP` in production.

---

## 7. REST API Contracts

### Health & Security
| Method | Endpoint | Protection | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Public | Liveness check |
| `GET` | `/ready` | Public | DB connectivity check |
| `GET` | `/v1/security/captcha` | IP Rate Limit | Returns a new one-time CAPTCHA challenge (`captcha_id` + base64 SVG image) |
| `POST` | `/v1/security/verify` | IP Rate Limit | Verifies Turnstile token + CAPTCHA answer + honeypot; sets `bball_verified` cookie |
| `GET` | `/v1/security/status` | Public | Checks if current browser has a valid `bball_verified` cookie |

### Teams & Players (Database-Backed, Read-Only Public API)
| Method | Endpoint | Protection | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/v1/teams` | IP Rate Limit | List all 30 NBA teams with computed total payroll & cap status |
| `GET` | `/v1/teams/{id}/players` | IP Rate Limit | List roster for a team |
| `GET` | `/v1/players?search=&team_id=` | IP Rate Limit | Search players across the league |

> **Security Note**: No public `POST`/`PUT`/`DELETE` player endpoints are exposed in v1. All roster updates are performed exclusively via internal CLI tools (`cmd/seed` and `cmd/importcsv`).

### Trade Simulation & AI Endpoints
| Method | Endpoint | Protection | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/v1/trades/find-by-target` | Verified Cookie + AI Rate Limit | **Mode 1a**: `{ my_team_id, target_team_id, target_player_id }` → returns 2–3 AI trade packages from `my_team` + picks + salary checks |
| `POST` | `/v1/trades/find-by-offer` | Verified Cookie + AI Rate Limit | **Mode 1b**: `{ my_team_id, offered_player_id, target_team_id? }` → returns 2–3 AI return packages (or best-fit teams if `target_team_id` omitted) |
| `POST` | `/v1/trades/evaluate` | Verified Cookie + AI Rate Limit | **Mode 2**: `{ team_a_id, team_a_player_ids[], team_a_picks[], team_b_id, team_b_player_ids[], team_b_picks[] }` → returns salary cap report + AI fairness score, verdict, suggested filler players / draft picks, and historical comps |

---

## 8. Frontend UI/UX Design (Portfolio-Grade)

- **Visual Theme**: Sleek dark-mode sports analytics aesthetic (`#0B0F19` canvas, glassmorphic cards, dynamic team primary-color accents, crisp typography with tabular numerals for salaries and stats).
- **Layout**:
  1. **Top Bar**: App logo (`bballtrade`), "My Team" selector pill, "+ Add Player" button, and Human Verification status badge.
  2. **Verification Gate Modal**: Appears cleanly before the first AI request (or when clicking Verify), combining the Cloudflare Turnstile widget and the interactive CAPTCHA image input.
  3. **Mode Switcher Tabs**:
     - `Target a Player` (Mode 1a)
     - `Shop My Player` (Mode 1b)
     - `Trade Machine` (Mode 2)
  4. **Interactive Trade Workspace**:
     - Side-by-side team panels with searchable player cards showing position, age, salary, PPG/RPG/APG, and contract years.
     - Live **Salary Cap Gauge Bar** showing Current vs. Post-Trade payroll against the Salary Cap (\$140.6M), Luxury Tax (\$170.8M), and First Apron (\$178.1M) with clear amber/red warning pills.
  5. **AI GM Report Panel**:
     - Visual **Fairness Balance Meter** (Team A ↔ Equal ↔ Team B).
     - **Recommended Draft Pick / Filler Adjustments** highlighted as actionable chips (e.g., `+ 1 Unprotected 1st Round Pick`, `+ 2 Second Round Picks`).
     - **Comparable Historical Trades** section showing the real-world benchmark deals Gemini referenced.

---

## 9. Local-First Development & Production Deployment Strategy

### Stage A: Local-First Development (Phases 1–8)
Everything is built and verified 100% locally first before touching cloud infrastructure:
- **PostgreSQL 16**: Runs locally via `docker-compose.yml` (port `5432`).
- **Go Backend**: Runs locally via `go run ./cmd/api` (port `8080`) with `.env` pointing to local Postgres, Cloudflare Turnstile official dummy test keys (`1x00000000000000000000AA` / `1x0000000000000000000000000000000AA`), and your Gemini API key.
- **Next.js Frontend**: Runs locally via `npm run dev` (port `3000`) proxying/calling `http://localhost:8080`.
- **Full-Stack Local Parity**: Verified via `docker-compose up --build` so containers match production behavior.

### Stage B: Production Deployment Strategy (Phase 9)
Designed for **low-cost / free-tier portfolio hosting** with zero code changes (config-only via environment variables):

1. **Option 1 — Managed PaaS *(Easiest & Free/Low-Cost Portfolio Setup)***:
   - **Frontend (Next.js)**: Deploy to **Vercel** (free tier, automatic HTTPS, global CDN, GitHub push-to-deploy).
   - **Backend (Go API)**: Deploy Docker image to **Render**, **Fly.io**, or **Railway** (tiny ~18MB Go container, low RAM footprint).
   - **Database (PostgreSQL)**: Managed Postgres on **Neon** or **Supabase** (free tier) or Railway Postgres; run migrations + `seed` binary once against `DATABASE_URL`.
2. **Option 2 — Single VPS *(Full Control, ~$5/mo)***:
   - Deploy the entire `docker-compose.prod.yml` stack (Postgres + Go API + Next.js) on a single VPS (DigitalOcean / Hetzner) behind **Caddy** or **Cloudflare Tunnel** for automatic TLS and DDoS protection.

### Production Hardening Checklist (Phase 9)
- Swap Cloudflare Turnstile dummy test keys for real production Site Key & Secret Key bound to your domain.
- Set `COOKIE_SECURE=true`, `COOKIE_SAMESITE=None` (if frontend/backend are on different domains) or `Lax` (same root domain e.g. `app.yourdomain.com` + `api.yourdomain.com`), and strict `CORS_ALLOWED_ORIGINS`.
- Configure strong random `COOKIE_HMAC_SECRET` and enable `TRUST_PROXY_HEADERS=true` (`CF-Connecting-IP` / `X-Forwarded-For`) so per-IP rate limiting tracks real visitors.
- Set Gemini API billing/quota alerts in Google AI Studio so unexpected traffic can never cause surprise charges.

