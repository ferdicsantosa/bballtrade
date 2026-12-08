"use client";

import React from "react";
import { AlertTriangle, CheckCircle2 } from "lucide-react";
import { formatMoney } from "@/lib/api";
import type {
  EvaluateTradeResponse,
  FindTradesResponse,
  HistoricalTrade,
} from "@/lib/types";
import { SalaryCapBar } from "./SalaryCapBar";

function HistoricalCompsSection({ comps }: { comps: HistoricalTrade[] }) {
  if (!comps || comps.length === 0) return null;
  return (
    <section className="border-t-2 border-arena pt-5">
      <div className="mb-3 flex items-baseline justify-between gap-2">
        <h3 className="font-display text-2xl font-bold text-arena">
          Comparable NBA trades
        </h3>
        <span className="text-xs text-slate-500">
          League market benchmarks
        </span>
      </div>
      <div className="divide-y divide-slate-200 border border-slate-200 bg-white">
        {comps.map((c) => (
          <div key={c.id || c.title} className="p-4">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <h4 className="text-sm font-bold text-arena">{c.title}</h4>
              <span className="tabular-nums text-xs font-semibold text-nba-blue">
                {c.season}
              </span>
            </div>
            <p className="mt-1 max-w-[74ch] text-xs leading-relaxed text-slate-700">
              {c.summary}
            </p>
            <p className="mt-1.5 max-w-[74ch] text-xs font-semibold text-nba-blue">
              Takeaway: {c.valuation_lesson}
            </p>
          </div>
        ))}
      </div>
    </section>
  );
}

export function DiscoveryResults({ data }: { data: FindTradesResponse }) {
  return (
    <div className="space-y-8">
      {/* Scouting Brief */}
      <section className="border border-nba-blue/25 bg-nba-blue/[0.04] p-5">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h3 className="font-display text-2xl font-bold text-arena">
            {data.focus_player.name} trade market
          </h3>
          <span className="tabular-nums text-sm font-bold text-nba-blue">
            {formatMoney(data.focus_player.salary_usd)} salary
          </span>
        </div>
        <p className="mt-2 max-w-[74ch] text-sm leading-relaxed text-slate-700">
          {data.headline_summary}
        </p>
      </section>

      {/* Proposed Deal Sheets */}
      <section className="grid gap-5 lg:grid-cols-3">
        {data.packages.map((pkg, idx) => (
          <article
            key={idx}
            className="flex flex-col justify-between border border-slate-200 bg-white"
          >
            <div>
              <div className="flex items-start justify-between gap-3 border-b border-slate-200 bg-muted/60 px-4 py-3">
                <div>
                  <h4 className="font-display text-xl font-bold leading-tight text-arena">
                    {pkg.title}
                  </h4>
                  <p className="mt-0.5 text-xs text-slate-600">
                    With {pkg.partner_team_name} ({pkg.partner_team_abbr})
                  </p>
                </div>
                <div className="shrink-0 bg-arena px-2.5 py-1 text-right text-white">
                  <div className="font-display text-lg font-bold leading-none tabular-nums">
                    {pkg.fairness_score}
                  </div>
                  <div className="text-[10px] text-white/75">of 100</div>
                </div>
              </div>

              <div className="space-y-4 p-4">
                <div className="grid grid-cols-2 gap-3 border-b border-slate-200 pb-4">
                  <div>
                    <div className="mb-1.5 text-xs font-bold text-nba-red">
                      {data.my_team.abbreviation} sends
                    </div>
                    <ul className="space-y-1 text-xs text-arena">
                      {pkg.my_team_sends_players.map((p, i) => (
                        <li key={i} className="font-medium">
                          {p}
                        </li>
                      ))}
                      {pkg.my_team_sends_picks?.map((pk, i) => (
                        <li
                          key={`pk-${i}`}
                          className="font-semibold text-nba-gold"
                        >
                          + {pk}
                        </li>
                      ))}
                    </ul>
                  </div>

                  <div className="border-l border-slate-200 pl-3">
                    <div className="mb-1.5 text-xs font-bold text-nba-green">
                      {data.my_team.abbreviation} receives
                    </div>
                    <ul className="space-y-1 text-xs text-arena">
                      {pkg.my_team_receives_players.map((p, i) => (
                        <li key={i} className="font-medium">
                          {p}
                        </li>
                      ))}
                      {pkg.my_team_receives_picks?.map((pk, i) => (
                        <li
                          key={`rpk-${i}`}
                          className="font-semibold text-nba-gold"
                        >
                          + {pk}
                        </li>
                      ))}
                    </ul>
                  </div>
                </div>

                <p className="text-xs leading-relaxed text-slate-700">
                  {pkg.gm_reasoning}
                </p>
              </div>
            </div>

            {pkg.salary_check && (
              <div className="border-t border-slate-200 bg-court px-4 py-2.5 text-xs font-semibold">
                {pkg.salary_check.overall_cap_legal ? (
                  <span className="inline-flex items-center gap-1.5 text-nba-green">
                    <CheckCircle2 className="h-3.5 w-3.5" />
                    Salary match legal
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1.5 text-nba-red">
                    <AlertTriangle className="h-3.5 w-3.5" />
                    Needs filler salary to match cap
                  </span>
                )}
              </div>
            )}
          </article>
        ))}
      </section>

      <HistoricalCompsSection comps={data.historical_comps} />
    </div>
  );
}

export function EvaluationResults({ data }: { data: EvaluateTradeResponse }) {
  const verdictLabel =
    data.verdict === "equal"
      ? "Balanced deal"
      : data.verdict === "favors_team_a"
      ? `Favors ${data.team_a.abbreviation}`
      : `Favors ${data.team_b.abbreviation}`;

  const verdictTone =
    data.verdict === "equal"
      ? "bg-nba-green text-white"
      : "bg-nba-red text-white";

  return (
    <div className="space-y-8">
      {/* Arena Broadcast Scoreboard Verdict */}
      <section className="border border-slate-200 bg-white">
        <div className="flex flex-wrap items-center justify-between gap-4 bg-arena px-5 py-4 text-white">
          <div className="flex items-baseline gap-4">
            <span className="font-display text-4xl font-bold leading-none tabular-nums">
              {data.fairness_score}
            </span>
            <div>
              <h3 className="font-display text-2xl font-bold leading-none">
                Trade verdict
              </h3>
              <p className="mt-1 text-xs text-white/75">
                Scale from 0 ({data.team_b.abbreviation}) through 50 (even) to
                100 ({data.team_a.abbreviation})
              </p>
            </div>
          </div>

          <span
            className={`px-3.5 py-1.5 font-display text-lg font-bold tracking-wide ${verdictTone}`}
          >
            {verdictLabel}
          </span>
        </div>

        <div className="space-y-5 p-5">
          {/* Scoreboard Fairness Track */}
          <div>
            <div className="mb-1.5 flex items-center justify-between text-xs font-semibold text-slate-600">
              <span>Favors {data.team_b.abbreviation}</span>
              <span>Even (50)</span>
              <span>Favors {data.team_a.abbreviation}</span>
            </div>
            <div className="relative h-3 w-full bg-muted">
              <div className="absolute left-1/2 top-0 h-full w-[2px] -translate-x-1/2 bg-slate-400" />
              <div
                className="absolute top-1/2 h-5 w-2.5 -translate-x-1/2 -translate-y-1/2 bg-nba-blue ring-2 ring-white transition-all"
                style={{
                  left: `${Math.min(100, Math.max(0, data.fairness_score))}%`,
                }}
              />
            </div>
          </div>

          <p className="max-w-[74ch] text-sm leading-relaxed text-arena">
            {data.summary}
          </p>

          {/* Balancing Adjustments */}
          {data.balancing && (
            <div className="border border-nba-gold/40 bg-nba-gold/[0.06] p-4">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <h4 className="font-display text-xl font-bold text-arena">
                  Draft pick and cap balancing
                </h4>
                {data.balancing.team_that_needs_to_add &&
                  data.balancing.team_that_needs_to_add !== "none" && (
                    <span className="text-xs font-bold text-nba-red">
                      {data.balancing.team_that_needs_to_add} needs to add
                    </span>
                  )}
              </div>
              <p className="mt-1.5 max-w-[74ch] text-xs leading-relaxed text-slate-700">
                {data.balancing.explanation}
              </p>

              {(data.balancing.recommended_picks?.length > 0 ||
                data.balancing.recommended_fillers?.length > 0) && (
                <div className="mt-3 flex flex-wrap gap-2">
                  {data.balancing.recommended_picks?.map((pick, i) => (
                    <span
                      key={`pick-${i}`}
                      className="border border-nba-gold/50 bg-white px-2.5 py-1 text-xs font-bold text-arena"
                    >
                      + {pick}
                    </span>
                  ))}
                  {data.balancing.recommended_fillers?.map((filler, i) => (
                    <span
                      key={`filler-${i}`}
                      className="border border-nba-blue/30 bg-white px-2.5 py-1 text-xs font-semibold text-nba-blue"
                    >
                      + Filler: {filler}
                    </span>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      </section>

      {/* Deterministic Salary Cap Impact */}
      <section className="grid gap-4 md:grid-cols-2">
        <SalaryCapBar
          teamAbbr={data.team_a.abbreviation}
          teamColor={data.team_a.primary_color}
          currentPayroll={data.salary_check.team_a.current_payroll_usd}
          postTradePayroll={data.salary_check.team_a.post_trade_payroll_usd}
          thresholds={data.salary_check.thresholds}
          warnings={data.salary_check.team_a.warnings}
        />
        <SalaryCapBar
          teamAbbr={data.team_b.abbreviation}
          teamColor={data.team_b.primary_color}
          currentPayroll={data.salary_check.team_b.current_payroll_usd}
          postTradePayroll={data.salary_check.team_b.post_trade_payroll_usd}
          thresholds={data.salary_check.thresholds}
          warnings={data.salary_check.team_b.warnings}
        />
      </section>

      {/* Player Contract & Value Grades */}
      {data.player_breakdowns?.length > 0 && (
        <section className="border-t-2 border-arena pt-5">
          <h3 className="mb-3 font-display text-2xl font-bold text-arena">
            Player contract grades
          </h3>
          <div className="grid gap-4 md:grid-cols-2">
            {data.player_breakdowns.map((pb, idx) => (
              <div
                key={idx}
                className="flex items-start justify-between gap-4 border border-slate-200 bg-white p-4"
              >
                <div>
                  <div className="text-sm font-bold text-arena">
                    {pb.player_name}{" "}
                    <span className="font-normal text-slate-500">
                      ({pb.team_abbr})
                    </span>
                  </div>
                  <p className="mt-1 text-xs leading-relaxed text-slate-700">
                    {pb.value_summary}
                  </p>
                </div>
                <span className="shrink-0 bg-nba-blue px-3 py-1 font-display text-xl font-bold text-white">
                  {pb.contract_grade}
                </span>
              </div>
            ))}
          </div>
        </section>
      )}

      <HistoricalCompsSection comps={data.historical_comps} />
    </div>
  );
}
