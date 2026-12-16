export type CapStatus =
  | "under_cap"
  | "over_cap"
  | "over_luxury_tax"
  | "over_first_apron"
  | "over_second_apron";

export interface CapThresholds {
  salary_cap_usd: number;
  luxury_tax_usd: number;
  first_apron_usd: number;
  second_apron_usd?: number;
}

export interface TeamWithPayroll {
  id: number;
  abbreviation: string;
  name: string;
  conference: string;
  division: string;
  primary_color: string;
  secondary_color: string;
  team_direction: string;
  total_payroll_usd: number;
  player_count: number;
  cap_status: CapStatus;
  cap_warnings?: string[];
}

export interface Player {
  id: string;
  team_id: number;
  team_abbreviation?: string;
  name: string;
  position: string;
  age: number;
  salary_usd: number;
  contract_years_left: number;
  ppg: number;
  rpg: number;
  apg: number;
  market_value: number;
  potential_tier: string;
}

export interface HistoricalTrade {
  id: number;
  season: string;
  title: string;
  tier: string;
  summary: string;
  valuation_lesson: string;
}

export interface DraftPick {
  round: 1 | 2;
  protection?: string;
  count: number;
}

export interface TeamSalaryImpact {
  team_id: number;
  team_abbreviation: string;
  current_payroll_usd: number;
  outgoing_salary_usd: number;
  incoming_salary_usd: number;
  post_trade_payroll_usd: number;
  net_salary_change_usd: number;
  pre_trade_cap_status: CapStatus;
  post_trade_cap_status: CapStatus;
  salary_match_valid: boolean;
  max_incoming_allowed_usd: number;
  filler_needed_usd: number;
  warnings: string[];
}

export interface SalaryCheckResult {
  thresholds: CapThresholds;
  team_a: TeamSalaryImpact;
  team_b: TeamSalaryImpact;
  teams?: TeamSalaryImpact[];
  overall_cap_legal: boolean;
  summary_warnings: string[];
}

export interface SuggestedTradePackage {
  title: string;
  partner_team_abbr: string;
  partner_team_name: string;
  my_team_sends_players: string[];
  my_team_sends_picks: string[];
  my_team_receives_players: string[];
  my_team_receives_picks: string[];
  fairness_score: number;
  verdict: string;
  gm_reasoning: string;
  salary_check?: SalaryCheckResult;
}

export interface FindTradesResponse {
  mode: string;
  my_team: TeamWithPayroll;
  focus_player: Player;
  headline_summary: string;
  packages: SuggestedTradePackage[];
  historical_comps: HistoricalTrade[];
}

export interface PlayerValueBreakdown {
  player_name: string;
  team_abbr: string;
  contract_grade: string;
  value_summary: string;
}

export interface BalancingAdjustment {
  team_that_needs_to_add: string;
  recommended_picks: string[];
  recommended_fillers: string[];
  explanation: string;
}

export interface MultiTeamGrade {
  team_id: number;
  team_abbr: string;
  team_name: string;
  grade: string;
  verdict_label: string;
  receives_players: string[];
  receives_picks: string[];
  sends_players: string[];
  sends_picks: string[];
  rationale: string;
}

export interface EvaluateTradeResponse {
  is_multi_team?: boolean;
  team_a: TeamWithPayroll;
  team_b: TeamWithPayroll;
  team_a_players: Player[];
  team_b_players: Player[];
  teams?: TeamWithPayroll[];
  team_grades?: MultiTeamGrade[];
  salary_check: SalaryCheckResult;
  fairness_score: number;
  verdict: "equal" | "favors_team_a" | "favors_team_b" | string;
  summary: string;
  balancing: BalancingAdjustment;
  player_breakdowns: PlayerValueBreakdown[];
  historical_comps: HistoricalTrade[];
}

export interface CaptchaResponse {
  captcha_id: string;
  image_data: string;
  expires_at: string;
  turnstile_site_key: string;
}

export interface SecurityStatusResponse {
  verified: boolean;
  vip?: boolean;
  expires_at?: string;
  turnstile_site_key: string;
}
