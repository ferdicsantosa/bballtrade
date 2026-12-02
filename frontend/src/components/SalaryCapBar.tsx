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

function classify(payroll: number, t: CapThresholds): CapStatus {
  if (payroll >= t.first_apron_usd) return "over_first_apron";
  if (payroll >= t.luxury_tax_usd) return "over_luxury_tax";
  if (payroll >= t.salary_cap_usd) return "over_cap";
  return "under_cap";
}

const STATUS_BADGE: Record<
  CapStatus,
  { label: string; className: string }
> = {
  under_cap: {
    label: "Under Cap",
    className: "bg-emerald-500/15 text-emerald-300 border-emerald-500/30",
  },
  over_cap: {
    label: "Over Salary Cap",
    className: "bg-sky-500/15 text-sky-300 border-sky-500/30",
  },
  over_luxury_tax: {
    label: "Over Luxury Tax",
    className: "bg-amber-500/15 text-amber-300 border-amber-500/30",
  },
  over_first_apron: {
    label: "Over 1st Apron",
    className: "bg-rose-500/15 text-rose-300 border-rose-500/30",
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
  const displayPayroll = postTradePayroll ?? currentPayroll;
  const maxScale = Math.max(thresholds.first_apron_usd * 1.28, displayPayroll * 1.05);
  const pct = (v: number) => Math.min(100, Math.max(0, (v / maxScale) * 100));

  const status = classify(displayPayroll, thresholds);
  const badge = STATUS_BADGE[status];
  const delta =
    postTradePayroll !== undefined ? postTradePayroll - currentPayroll : 0;

  return (
    <div className="rounded-xl border border-slate-800/90 bg-court-950/70 p-3.5">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span
            className="inline-block h-2.5 w-2.5 rounded-full"
            style={{ backgroundColor: teamColor }}
          />
          <span className="text-xs font-semibold uppercase tracking-wider text-slate-300">
            {teamAbbr} Payroll
          </span>
          <span className="font-mono text-sm font-bold text-white">
            {formatMoney(displayPayroll)}
          </span>
          {postTradePayroll !== undefined && delta !== 0 && (
            <span
              className={`font-mono text-xs font-medium ${
                delta > 0 ? "text-amber-400" : "text-emerald-400"
              }`}
            >
              ({delta > 0 ? "+" : ""}
              {formatMoney(delta)})
            </span>
          )}
        </div>

        <span
          className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${badge.className}`}
        >
          {status === "under_cap" ? (
            <CheckCircle2 className="h-3 w-3" />
          ) : (
            <AlertTriangle className="h-3 w-3" />
          )}
          {badge.label}
        </span>
      </div>

      {/* Progress Gauge */}
      <div className="relative h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
        <div
          className={`h-full rounded-full transition-all duration-300 ${
            status === "over_first_apron"
              ? "bg-gradient-to-r from-amber-500 to-rose-500"
              : status === "over_luxury_tax"
              ? "bg-gradient-to-r from-sky-500 to-amber-500"
              : status === "over_cap"
              ? "bg-gradient-to-r from-emerald-500 to-sky-500"
              : "bg-emerald-500"
          }`}
          style={{ width: `${pct(displayPayroll)}%` }}
        />
        {/* Cap Line Marker */}
        <div
          title={`Salary Cap: ${formatMoney(thresholds.salary_cap_usd)}`}
          className="absolute top-0 h-full w-0.5 bg-sky-300/80"
          style={{ left: `${pct(thresholds.salary_cap_usd)}%` }}
        />
        {/* Luxury Tax Marker */}
        <div
          title={`Luxury Tax: ${formatMoney(thresholds.luxury_tax_usd)}`}
          className="absolute top-0 h-full w-0.5 bg-amber-300/90"
          style={{ left: `${pct(thresholds.luxury_tax_usd)}%` }}
        />
        {/* First Apron Marker */}
        <div
          title={`1st Apron: ${formatMoney(thresholds.first_apron_usd)}`}
          className="absolute top-0 h-full w-0.5 bg-rose-400/90"
          style={{ left: `${pct(thresholds.first_apron_usd)}%` }}
        />
      </div>

      {!compact && (
        <div className="mt-1.5 flex items-center justify-between text-[10px] text-slate-500">
          <span>Cap {formatMoney(thresholds.salary_cap_usd)}</span>
          <span>Tax {formatMoney(thresholds.luxury_tax_usd)}</span>
          <span>1st Apron {formatMoney(thresholds.first_apron_usd)}</span>
        </div>
      )}

      {warnings && warnings.length > 0 && (
        <div className="mt-2.5 space-y-1">
          {warnings.map((w, i) => (
            <div
              key={i}
              className="flex items-start gap-1.5 rounded-lg border border-amber-500/20 bg-amber-500/5 px-2.5 py-1.5 text-[11px] leading-snug text-amber-200/90"
            >
              <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-400" />
              <span>{w}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
