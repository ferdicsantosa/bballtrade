"use client";

import React from "react";
import {
  AlertTriangle,
  ArrowLeftRight,
  Award,
  CheckCircle2,
  History,
  Scale,
  Sparkles,
} from "lucide-react";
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
    <div className="rounded-2xl border border-slate-800 bg-court-900/70 p-5">
      <div className="mb-3 flex items-center gap-2 text-sm font-semibold text-white">
        <History className="h-4 w-4 text-sky-400" />
        Historical NBA Trade Benchmarks Referenced by AI
      </div>
      <div className="grid gap-3 md:grid-cols-2">
        {comps.map((c) => (
          <div
            key={c.id || c.title}
            className="rounded-xl border border-slate-800/80 bg-court-950/60 p-3.5"
          >
            <div className="mb-1 flex items-center justify-between gap-2">
              <span className="text-xs font-bold text-white">{c.title}</span>
              <span className="rounded bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-slate-300">
                {c.season}
              </span>
            </div>
            <p className="text-[11px] leading-relaxed text-slate-400">
              {c.summary}
            </p>
            <p className="mt-1.5 text-[11px] italic text-sky-300/90">
              GM Lesson: {c.valuation_lesson}
            </p>
          </div>
        ))}
      </div>
    </div>
  );
}

export function DiscoveryResults({ data }: { data: FindTradesResponse }) {
  return (
    <div className="space-y-6">
      {/* Headline Summary */}
      <div className="rounded-2xl border border-sky-500/30 bg-gradient-to-br from-sky-500/10 via-court-900 to-court-900 p-5">
        <div className="mb-1.5 flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-sky-400">
          <Sparkles className="h-4 w-4" />
          AI Front Office Scout · {data.focus_player.name} (
          {formatMoney(data.focus_player.salary_usd)})
        </div>
        <p className="text-sm leading-relaxed text-slate-200">
          {data.headline_summary}
        </p>
      </div>

      {/* Trade Packages */}
      <div className="grid gap-5 lg:grid-cols-3">
        {data.packages.map((pkg, idx) => (
          <div
            key={idx}
            className="flex flex-col justify-between rounded-2xl border border-slate-800 bg-court-900 p-5 shadow-lg"
          >
            <div>
              <div className="mb-3 flex items-start justify-between gap-2">
                <div>
                  <span className="text-[10px] font-bold uppercase tracking-wider text-sky-400">
                    Option #{idx + 1} · {pkg.partner_team_abbr}
                  </span>
                  <h4 className="text-base font-bold text-white">
                    {pkg.title}
                  </h4>
                  <p className="text-xs text-slate-400">
                    Partner: {pkg.partner_team_name}
                  </p>
                </div>
                <span className="rounded-full border border-slate-700 bg-slate-800/80 px-2.5 py-1 font-mono text-xs font-bold text-emerald-300">
                  {pkg.fairness_score}/100
                </span>
              </div>

              {/* Outgoing vs Incoming */}
              <div className="my-4 space-y-3 rounded-xl border border-slate-800/80 bg-court-950/70 p-3.5">
                <div>
                  <div className="mb-1 text-[10px] font-bold uppercase tracking-wider text-rose-400">
                    {data.my_team.abbreviation} Sends
                  </div>
                  <ul className="space-y-1 text-xs text-slate-200">
                    {pkg.my_team_sends_players.map((p, i) => (
                      <li key={i} className="font-medium">
                        • {p}
                      </li>
                    ))}
                    {pkg.my_team_sends_picks?.map((pk, i) => (
                      <li key={`pk-${i}`} className="text-amber-300">
                        + {pk}
                      </li>
                    ))}
                  </ul>
                </div>

                <div className="border-t border-slate-800/80 pt-2.5">
                  <div className="mb-1 text-[10px] font-bold uppercase tracking-wider text-emerald-400">
                    {data.my_team.abbreviation} Receives
                  </div>
                  <ul className="space-y-1 text-xs text-slate-200">
                    {pkg.my_team_receives_players.map((p, i) => (
                      <li key={i} className="font-medium">
                        • {p}
                      </li>
                    ))}
                    {pkg.my_team_receives_picks?.map((pk, i) => (
                      <li key={`rpk-${i}`} className="text-amber-300">
                        + {pk}
                      </li>
                    ))}
                  </ul>
                </div>
              </div>

              <p className="text-xs leading-relaxed text-slate-300">
                {pkg.gm_reasoning}
              </p>
            </div>

            {pkg.salary_check && (
              <div className="mt-4 border-t border-slate-800 pt-3">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  {pkg.salary_check.overall_cap_legal ? (
                    <>
                      <CheckCircle2 className="h-4 w-4 text-emerald-400" />
                      <span className="text-emerald-300">
                        Salary Matching Legal (125% + $250K)
                      </span>
                    </>
                  ) : (
                    <>
                      <AlertTriangle className="h-4 w-4 text-amber-400" />
                      <span className="text-amber-300">
                        Cap Warning — Needs Filler Salary
                      </span>
                    </>
                  )}
                </div>
              </div>
            )}
          </div>
        ))}
      </div>

      <HistoricalCompsSection comps={data.historical_comps} />
    </div>
  );
}

export function EvaluationResults({ data }: { data: EvaluateTradeResponse }) {
  const verdictBadge =
    data.verdict === "equal"
      ? {
          label: "Fair / Equal Value Trade",
          cls: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300",
        }
      : data.verdict === "favors_team_a"
      ? {
          label: `Favors ${data.team_a.abbreviation}`,
          cls: "border-amber-500/40 bg-amber-500/15 text-amber-300",
        }
      : {
          label: `Favors ${data.team_b.abbreviation}`,
          cls: "border-amber-500/40 bg-amber-500/15 text-amber-300",
        };

  return (
    <div className="space-y-6">
      {/* Executive Verdict + Fairness Meter */}
      <div className="rounded-2xl border border-slate-800 bg-court-900 p-6 shadow-xl">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <Scale className="h-5 w-5 text-sky-400" />
            <h3 className="text-lg font-bold text-white">
              AI GM Trade Evaluation
            </h3>
          </div>
          <span
            className={`rounded-full border px-3 py-1 text-xs font-bold ${verdictBadge.cls}`}
          >
            {verdictBadge.label}
          </span>
        </div>

        {/* Visual Fairness Balance Meter */}
        <div className="my-5">
          <div className="mb-1.5 flex items-center justify-between text-xs font-semibold">
            <span className="text-slate-300">
              Favors {data.team_b.abbreviation} (0)
            </span>
            <span className="text-emerald-400">
              Equal (50) · Score: {data.fairness_score}
            </span>
            <span className="text-slate-300">
              Favors {data.team_a.abbreviation} (100)
            </span>
          </div>
          <div className="relative h-3 w-full overflow-hidden rounded-full bg-gradient-to-r from-amber-500/50 via-emerald-500/60 to-amber-500/50">
            <div className="absolute left-1/2 top-0 h-full w-0.5 -translate-x-1/2 bg-white/50" />
            <div
              className="absolute top-1/2 h-4 w-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-white bg-sky-400 shadow-lg transition-all"
              style={{
                left: `${Math.min(100, Math.max(0, data.fairness_score))}%`,
              }}
            />
          </div>
        </div>

        <p className="text-sm leading-relaxed text-slate-200">{data.summary}</p>

        {/* Balancing Suggestions (Draft Picks & Fillers) */}
        {data.balancing && (
          <div className="mt-5 rounded-xl border border-amber-500/30 bg-amber-500/5 p-4">
            <div className="mb-2 flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-amber-300">
              <ArrowLeftRight className="h-4 w-4" />
              Suggested Value & Cap Adjustments
              {data.balancing.team_that_needs_to_add &&
                data.balancing.team_that_needs_to_add !== "none" && (
                  <span className="rounded bg-amber-500/20 px-2 py-0.5 text-[11px]">
                    {data.balancing.team_that_needs_to_add} should add
                  </span>
                )}
            </div>
            <p className="text-xs leading-relaxed text-slate-300">
              {data.balancing.explanation}
            </p>
            {(data.balancing.recommended_picks?.length > 0 ||
              data.balancing.recommended_fillers?.length > 0) && (
              <div className="mt-3 flex flex-wrap gap-2">
                {data.balancing.recommended_picks?.map((pick, i) => (
                  <span
                    key={`pick-${i}`}
                    className="rounded-lg border border-amber-500/40 bg-amber-500/15 px-2.5 py-1 text-xs font-semibold text-amber-200"
                  >
                    + {pick}
                  </span>
                ))}
                {data.balancing.recommended_fillers?.map((filler, i) => (
                  <span
                    key={`filler-${i}`}
                    className="rounded-lg border border-sky-500/40 bg-sky-500/15 px-2.5 py-1 text-xs font-semibold text-sky-200"
                  >
                    + Filler: {filler}
                  </span>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Deterministic Salary Cap Impact */}
      <div className="grid gap-4 md:grid-cols-2">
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
      </div>

      {/* Player Contract & Value Grades */}
      {data.player_breakdowns?.length > 0 && (
        <div className="rounded-2xl border border-slate-800 bg-court-900 p-5">
          <div className="mb-3 flex items-center gap-2 text-sm font-semibold text-white">
            <Award className="h-4 w-4 text-emerald-400" />
            Player Value & Contract Breakdown
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            {data.player_breakdowns.map((pb, idx) => (
              <div
                key={idx}
                className="flex items-start justify-between gap-3 rounded-xl border border-slate-800 bg-court-950/60 p-3.5"
              >
                <div>
                  <div className="text-sm font-bold text-white">
                    {pb.player_name}{" "}
                    <span className="text-xs font-normal text-slate-400">
                      ({pb.team_abbr})
                    </span>
                  </div>
                  <p className="mt-1 text-xs leading-relaxed text-slate-300">
                    {pb.value_summary}
                  </p>
                </div>
                <span className="shrink-0 rounded-lg border border-sky-500/30 bg-sky-500/15 px-2.5 py-1 font-mono text-sm font-bold text-sky-300">
                  {pb.contract_grade}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}

      <HistoricalCompsSection comps={data.historical_comps} />
    </div>
  );
}
