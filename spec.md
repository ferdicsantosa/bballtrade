# NBA Trade Simulator (`bballtrade`) — Product Specification

## 1. Overview & Goal
**`bballtrade`** is a public, portfolio-grade **AI-powered NBA Trade Simulator** that helps basketball fans explore, build, and evaluate realistic NBA player trades.

Users can act as the General Manager (GM) of any NBA team to:
- Discover realistic trade packages to **acquire** a target player from another team.
- Discover realistic trade partners and return packages when **shopping** a player from their own team.
- Evaluate a proposed trade between players on two teams—combining **NBA salary-cap & salary-matching checks** with **AI-driven valuation** (contract, market value, age/potential, and historical trade benchmarks) to determine whether the trade is fair or requires additional filler players or draft picks.

---

## 2. Target Audience & Deployment Goal
- **Audience**: NBA fans, fantasy basketball players, and technical reviewers/recruiters viewing this as a production portfolio project.
- **UI/UX Standard**: Modern, sleek, responsive web application (sports-analytics aesthetic with team colors, salary cap gauges, trade fairness meters, and structured AI scouting/GM analysis).
- **Access Model**: Public access with **no user registration or login**, protected by **multi-layered anti-bot verification** (Cloudflare Turnstile + CAPTCHA challenge + IP rate limiting) to protect LLM API quotas.

---

## 3. Core Features & User Flows

### Feature 1: GM Trade Finder (AI-Assisted Discovery)
The user first selects **My Team** (the NBA team they act as). From there, two discovery modes are available:

#### 1a. Target-First Mode ("I want this player")
1. User selects a **Target Team** and a **Target Player** they want to acquire.
2. User clicks **"Find Possible Trades"**.
3. System computes salary-matching constraints and sends both rosters + player profiles + historical trade benchmarks to **Gemini AI**.
4. System returns **2–3 realistic trade package options** from the user's roster (including optional filler players and estimated 1st/2nd-round draft picks if player value is unequal), along with:
   - Salary impact & cap warnings for both teams.
   - Fairness verdict & reasoning (contract, current value, upside/potential, team fit).

#### 1b. Offer-First Mode ("I want to trade away my player")
1. User selects a **Player from My Team** they want to shop.
2. User can either:
   - **Select a specific Target Team**, OR
   - **Leave Target Team as "AI Suggest Best Fits"** so Gemini identifies the most logical trade partner teams based on roster need, contract fit, and timeline.
3. System returns **2–3 realistic return packages** (target team, incoming players, and any draft picks needed on either side to equalize value) with salary warnings and GM reasoning.

---

### Feature 2: Head-to-Head Trade Evaluator (Trade Machine)
1. User selects **Team A** + one or more players from Team A, and **Team B** + one or more players from Team B (supports 1-for-1 as well as multi-player packages).
2. *(Optional)* User can attach draft picks (1st-round / 2nd-round) to either side.
3. System immediately computes deterministic **Salary & Cap Math**:
   - Outgoing vs. incoming salary for both teams.
   - Current team payroll vs. common NBA cap thresholds (Salary Cap, Luxury Tax, First Apron).
   - Simplified salary-matching check & cap warning badges.
4. User clicks **"Evaluate Trade with AI"**.
5. Gemini AI evaluates the trade based on **contract value, current market value, age/potential, and historical NBA trade comps** and returns:
   - **Trade Verdict**: `Equal / Fair`, `Favors Team A`, or `Favors Team B` (with a 0–100 fairness score).
   - **Suggested Adjustments**: If unequal, specifies **which team needs to add value**, recommending concrete **filler player(s)** from that roster and/or **how many 1st-round or 2nd-round draft picks** are needed to balance the deal.
   - **Detailed Breakdown**: Value analysis per player + comparable past NBA trades used as reference.

---

### Feature 3: Player & Roster Database (Local-First Read-Only API + Internal CLI)
1. All 30 NBA teams and their key roster players (at least 10 rotation players per team) are stored in **PostgreSQL**, pre-populated from a **curated seed dataset** (so the app does not depend on external paid NBA APIs at runtime).
2. Each player record includes: name, team, position, age, annual salary, contract years remaining, key season stats (PPG, RPG, APG), market value score, and potential/upside tier.
3. **Internal CLI Data Management**: To eliminate public write attack surfaces, the public API is **100% read-only** for roster data. Roster updates and seasonal refreshes are handled exclusively via internal CLI tools (`make seed` and `make import-csv` using free Basketball-Reference CSV exports).

---

## 4. Domain & Business Rules

1. **Draft Picks (Simplified)**:
   - The system does **not** track actual team-by-team future draft pick inventory or Stepien Rule protections.
   - Instead, it estimates **how many 1st-round and/or 2nd-round draft picks** (and whether lightly/heavily protected) should be added by the short side to make the trade equal in value.
2. **Salary Cap & Salary Matching (Simplified + Warnings)**:
   - Each team's payroll is calculated as the sum of its roster's salaries in PostgreSQL.
   - Common NBA cap thresholds (configurable via env/config, defaulting to current NBA figures):
     - **Salary Cap**: \$140.6M
     - **Luxury Tax**: \$170.8M
     - **First Apron**: \$178.1M
   - **Warnings (Non-Blocking)**: If a team is over the Salary Cap, Luxury Tax, or First Apron (before or after the trade), display a clear **Cap Warning Badge** and show whether the trade violates the **simplified 125% + \$250K salary-matching rule**. Trades are still allowed to be evaluated by AI so users can see what filler salary is needed.
3. **AI Valuation & Historical Trade Context**:
   - No custom model training/fine-tuning is required.
   - The database stores a curated table of **Historical Benchmark NBA Trades** (e.g., star-for-picks blockbusters, starter-for-starter swaps, salary dumps).
   - At evaluation time, the backend retrieves relevant historical trade comps and passes structured player data + salary math + historical comps into **Google Gemini** (using OpenAI-compatible structured JSON output) to ground the AI's valuation.
4. **Database-First Persistence**:
   - Teams, players, historical benchmark trades, and recent AI trade evaluations (optional cache/history) are stored in PostgreSQL.

---

## 5. Multi-Layer Anti-Bot & Abuse Protection

Because there is no user login, the application protects access and AI endpoints with **3 layers of defense**:
1. **Layer 1 — Cloudflare Turnstile**: Primary non-intrusive human verification widget on the frontend, verified server-side against Cloudflare's `siteverify` API.
2. **Layer 2 — Interactive CAPTCHA Challenge**: A server-generated visual/math CAPTCHA challenge (or hCaptcha/reCAPTCHA v2 fallback) presented on the verification gate before unlocking AI trade features, ensuring bots that attempt to bypass a single provider are still blocked.
3. **Layer 3 — Signed Verification Session + Per-IP Rate Limiting + Honeypot**:
   - Passing Turnstile + CAPTCHA grants a short-lived, server-signed HTTP-only cookie/token (e.g., valid for 30 minutes) so legitimate users aren't re-prompted on every single click.
   - Go middleware enforces strict **per-IP rate limits** (e.g., 15 AI requests/hour and 60 read requests/minute) plus a hidden honeypot field on forms.

---

## 6. Out of Scope (v1) / Future Improvements
- User accounts, login, saved personal trade histories across devices.
- Admin web UI or HTTP endpoints (`POST/PUT /v1/players`) to add or update players on the fly (v1 uses internal CLI tools only for maximum security).
- Full NBA CBA edge cases (Sign-and-Trade, Poison Pill, Base Year Compensation, Bird Rights, 2nd Apron aggregation rules, exact Stepien Rule pick inventory).
- Live paid third-party NBA stats/contract API polling.
- 3-team or 4-team trades (v1 focuses on 2-team trades).

---

## 7. Success Criteria for v1
- All 30 NBA teams and curated rosters are seeded into PostgreSQL with a single command.
- Users can complete all 3 core flows (Target-First, Offer-First, Trade Evaluator) through a polished, responsive web UI.
- Salary cap totals, cap warnings, and 125% + \$250K matching status are computed deterministically and accurately.
- Gemini returns structured, realistic trade suggestions and draft-pick balancing advice grounded in player contracts, stats, potential, and historical trade comps.
- Unverified/bot requests to AI and write endpoints are rejected by Turnstile + CAPTCHA + rate-limiting middleware.
