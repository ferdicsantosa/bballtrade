import type {
  CapThresholds,
  CaptchaResponse,
  DraftPick,
  EvaluateTradeResponse,
  FindTradesResponse,
  Player,
  SecurityStatusResponse,
  TeamWithPayroll,
} from "./types";

const API_BASE = (
  process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080"
).replace(/\/$/, "");

export class APIError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.name = "APIError";
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers || {}),
    },
  });

  const payload = await res.json().catch(() => null);
  if (!res.ok || !payload?.success) {
    const msg =
      payload?.error || `Request failed with status ${res.status}`;
    throw new APIError(msg, res.status);
  }
  return payload.data as T;
}

export function formatMoney(usd: number): string {
  const abs = Math.abs(usd);
  const sign = usd < 0 ? "-" : "";
  if (abs >= 1_000_000) {
    return `${sign}$${(abs / 1_000_000).toFixed(2)}M`;
  }
  if (abs >= 1_000) {
    return `${sign}$${(abs / 1_000).toFixed(0)}K`;
  }
  return `${sign}$${abs}`;
}

export const api = {
  getSecurityStatus: () =>
    request<SecurityStatusResponse>("/v1/security/status"),

  getCaptcha: () => request<CaptchaResponse>("/v1/security/captcha"),

  verifyHuman: (body: {
    turnstile_token: string;
    captcha_id: string;
    captcha_answer: string;
    website: string;
    vip_passcode?: string;
  }) =>
    request<{ verified: boolean; vip: boolean; expires_at: string }>(
      "/v1/security/verify",
      {
        method: "POST",
        body: JSON.stringify(body),
      }
    ),

  getTeams: () =>
    request<{ thresholds: CapThresholds; teams: TeamWithPayroll[] }>(
      "/v1/teams"
    ),

  getTeamPlayers: (teamId: number) =>
    request<{ team_id: number; players: Player[] }>(
      `/v1/teams/${teamId}/players`
    ),

  findByTarget: (
    body: {
      my_team_id: number;
      target_team_id: number;
      target_player_id: string;
    },
    signal?: AbortSignal
  ) =>
    request<FindTradesResponse>("/v1/trades/find-by-target", {
      method: "POST",
      body: JSON.stringify(body),
      signal,
    }),

  findByOffer: (
    body: {
      my_team_id: number;
      offered_player_id: string;
      target_team_id?: number;
    },
    signal?: AbortSignal
  ) =>
    request<FindTradesResponse>("/v1/trades/find-by-offer", {
      method: "POST",
      body: JSON.stringify(body),
      signal,
    }),

  evaluateTrade: (
    body:
      | {
          team_a_id: number;
          team_a_player_ids: string[];
          team_a_picks: DraftPick[];
          team_a_goal?: string;
          team_b_id: number;
          team_b_player_ids: string[];
          team_b_picks: DraftPick[];
          team_b_goal?: string;
        }
      | {
          teams: {
            team_id: number;
            goal?: string;
            outgoing_players: { player_id: string; to_team_id: number }[];
            outgoing_picks?: {
              round: 1 | 2;
              protection?: string;
              count: number;
              to_team_id: number;
            }[];
          }[];
        },
    signal?: AbortSignal
  ) =>
    request<EvaluateTradeResponse>("/v1/trades/evaluate", {
      method: "POST",
      body: JSON.stringify(body),
      signal,
    }),
};
