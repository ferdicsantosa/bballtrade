CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS teams (
    id              SERIAL PRIMARY KEY,
    abbreviation    VARCHAR(5) UNIQUE NOT NULL,
    name            VARCHAR(100) NOT NULL,
    conference      VARCHAR(10) NOT NULL CHECK (conference IN ('East', 'West')),
    division        VARCHAR(30) NOT NULL,
    primary_color   VARCHAR(7) NOT NULL,
    secondary_color VARCHAR(7) NOT NULL,
    team_direction  VARCHAR(20) NOT NULL CHECK (team_direction IN ('contender', 'playoff', 'retooling', 'rebuilding'))
);

CREATE TABLE IF NOT EXISTS players (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id             INT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    name                VARCHAR(120) NOT NULL,
    position            VARCHAR(10) NOT NULL,
    age                 INT NOT NULL CHECK (age >= 18 AND age <= 50),
    salary_usd          BIGINT NOT NULL CHECK (salary_usd >= 0),
    contract_years_left INT NOT NULL CHECK (contract_years_left >= 1 AND contract_years_left <= 6),
    ppg                 NUMERIC(4,1) NOT NULL DEFAULT 0,
    rpg                 NUMERIC(4,1) NOT NULL DEFAULT 0,
    apg                 NUMERIC(4,1) NOT NULL DEFAULT 0,
    market_value        INT NOT NULL CHECK (market_value BETWEEN 1 AND 100),
    potential_tier      VARCHAR(20) NOT NULL CHECK (potential_tier IN ('superstar', 'all_star', 'starter', 'high_upside', 'role_player', 'veteran')),
    is_custom           BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT players_name_unique UNIQUE (name)
);

CREATE INDEX IF NOT EXISTS idx_players_team_id ON players(team_id);
CREATE INDEX IF NOT EXISTS idx_players_name_lower ON players(LOWER(name));

CREATE TABLE IF NOT EXISTS historical_trades (
    id               SERIAL PRIMARY KEY,
    season           VARCHAR(10) NOT NULL,
    title            VARCHAR(150) UNIQUE NOT NULL,
    tier             VARCHAR(30) NOT NULL CHECK (tier IN ('superstar', 'all_star', 'starter', 'role_player', 'salary_dump')),
    summary          TEXT NOT NULL,
    valuation_lesson TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_historical_trades_tier ON historical_trades(tier);
