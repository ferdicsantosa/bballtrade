"use client";

import React from "react";
import { AlertTriangle, CheckCircle2 } from "lucide-react";
import { formatMoney } from "@/lib/api";
import type { CapStatus, CapThresholds } from "@/lib/types";

interface SalaryCapBarProps {
  teamAbbr: string;
  teamColor: string;
  currentPayroll: number;
  postTradePayroll?: number;
  thresholds: CapThresholds;
  warnings?: string[];
  compact?: boolean;
}

const DEFAULT_SECOND_APRON = 188_931_000;

function classify(payroll: number, t: CapThresholds): CapStatus {
  const secondApron = t.second_apron_usd || DEFAULT_SECOND_APRON;
  if (payroll >= secondApron) return "over_second_apron";
  if (payroll >= t.first_apron_usd) return "over_first_apron";
  if (payroll >= t.luxury_tax_usd) return "over_luxury_tax";
  if (payroll >= t.salary_cap_usd) return "over_cap";
  return "under_cap";
}

const STATUS_META: Record<
  CapStatus,
  { label: string; textClass: string; barClass: string }
> = {
  under_cap: {
    label: "Under salary cap",
    textClass: "text-nba-green",
    barClass: "bg-nba-green",
  },
  over_cap: {
    label: "Over salary cap",
    textClass: "text-nba-blue",
    barClass: "bg-nba-blue",
  },
  over_luxury_tax: {
    label: "Over luxury tax",
    textClass: "text-nba-gold",
    barClass: "bg-nba-gold",
  },
  over_first_apron: {
    label: "Over first apron",
    textClass: "text-nba-red",
    barClass: "bg-nba-red",
  },
  over_second_apron: {
    label: "Over second apron",
    textClass: "text-nba-red",
    barClass: "bg-nba-red",
  },
};

export function SalaryCapBar({
  teamAbbr,
  teamColor,
  currentPayroll,
  postTradePayroll,
  thresholds,
  warnings,
  compact = false,
}: SalaryCapBarProps) {
  const secondApron = thresholds.second_apron_usd || DEFAULT_SECOND_APRON;
  const displayPayroll = postTradePayroll ?? currentPayroll;
  const maxScale = Math.max(secondApron * 1.2, displayPayroll * 1.05);
  const pct = (v: number) => Math.min(100, Math.max(0, (v / maxScale) * 100));

  const status = classify(displayPayroll, thresholds);
  const meta = STATUS_META[status];
  const delta =
    postTradePayroll !== undefined ? postTradePayroll - currentPayroll : 0;

  return (
    <div className="border border-slate-200 bg-white px-4 py-3">
      <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2">
        <div className="flex flex-wrap items-baseline gap-2.5">
          <span
            className="inline-block h-2.5 w-2.5 shrink-0 translate-y-[-1px]"
            style={{ backgroundColor: teamColor }}
          />
          <span className="font-display text-lg font-bold tracking-wide text-arena">
            {teamAbbr}
          </span>
          <span className="tabular-nums text-base font-bold text-arena">
            {formatMoney(displayPayroll)}
          </span>
          {postTradePayroll !== undefined && delta !== 0 && (
            <span
              className={`tabular-nums text-xs font-semibold ${
                delta > 0 ? "text-nba-red" : "text-nba-green"
              }`}
            >
              {delta > 0 ? "+" : ""}
              {formatMoney(delta)}
            </span>
          )}
        </div>

        <span
          className={`inline-flex items-center gap-1.5 text-xs font-semibold ${meta.textClass}`}
        >
          {status === "under_cap" ? (
            <CheckCircle2 className="h-3.5 w-3.5" />
          ) : (
            <AlertTriangle className="h-3.5 w-3.5" />
          )}
          {meta.label}
        </span>
      </div>

      {/* Cap Scale Track */}
      <div className="relative h-2 w-full bg-muted">
        <div
          className={`h-full transition-all duration-300 ${meta.barClass}`}
          style={{ width: `${pct(displayPayroll)}%` }}
        />
        <div
          title={`Salary cap: ${formatMoney(thresholds.salary_cap_usd)}`}
          className="absolute top-[-3px] h-3.5 w-[2px] bg-nba-blue"
          style={{ left: `${pct(thresholds.salary_cap_usd)}%` }}
        />
        <div
          title={`Luxury tax: ${formatMoney(thresholds.luxury_tax_usd)}`}
          className="absolute top-[-3px] h-3.5 w-[2px] bg-nba-gold"
          style={{ left: `${pct(thresholds.luxury_tax_usd)}%` }}
        />
        <div
          title={`First apron: ${formatMoney(thresholds.first_apron_usd)}`}
          className="absolute top-[-3px] h-3.5 w-[2px] bg-nba-red"
          style={{ left: `${pct(thresholds.first_apron_usd)}%` }}
        />
        <div
          title={`Second apron: ${formatMoney(secondApron)}`}
          className="absolute top-[-3px] h-3.5 w-[2px] bg-arena"
          style={{ left: `${pct(secondApron)}%` }}
        />
      </div>

      {!compact && (
        <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-600 tabular-nums">
          <span>Cap {formatMoney(thresholds.salary_cap_usd)}</span>
          <span>Tax {formatMoney(thresholds.luxury_tax_usd)}</span>
          <span>1st apron {formatMoney(thresholds.first_apron_usd)}</span>
          <span>2nd apron {formatMoney(secondApron)}</span>
        </div>
      )}

      {warnings && warnings.length > 0 && (
        <ul className="mt-2.5 space-y-1.5 border-t border-slate-200 pt-2.5">
          {warnings.map((w, i) => (
            <li
              key={i}
              className="flex items-start gap-2 text-xs leading-relaxed text-nba-red"
            >
              <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span>{w}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
