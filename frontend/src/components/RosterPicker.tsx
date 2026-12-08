"use client";

import React, { useMemo, useState } from "react";
import { Check, Search } from "lucide-react";
import { formatMoney } from "@/lib/api";
import type { Player } from "@/lib/types";

interface RosterPickerProps {
  title: string;
  subtitle?: string;
  players: Player[];
  selectedIds: string[];
  multiSelect?: boolean;
  loading?: boolean;
  accentColor?: string;
  onToggle: (player: Player) => void;
}

const TIER_LABEL: Record<string, string> = {
  superstar: "Superstar",
  all_star: "All-Star",
  high_upside: "High upside",
  starter: "Starter",
  role_player: "Rotation",
  veteran: "Veteran",
};

export function RosterPicker({
  title,
  subtitle,
  players,
  selectedIds,
  multiSelect = false,
  loading = false,
  accentColor = "#1D428A",
  onToggle,
}: RosterPickerProps) {
  const [query, setQuery] = useState("");

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return players;
    return players.filter(
      (p) =>
        p.name.toLowerCase().includes(q) ||
        p.position.toLowerCase().includes(q) ||
        p.potential_tier.toLowerCase().includes(q)
    );
  }, [players, query]);

  return (
    <div className="border border-slate-200 bg-white">
      {/* Ledger Header */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-muted/60 px-4 py-2.5">
        <div>
          <h3 className="font-display text-xl font-bold leading-none text-arena">
            {title}
          </h3>
          {subtitle && (
            <p className="mt-1 text-xs text-slate-600">{subtitle}</p>
          )}
        </div>

        <div className="flex items-center gap-3">
          <span className="text-xs font-semibold text-nba-blue">
            {selectedIds.length > 0
              ? `${selectedIds.length} selected`
              : multiSelect
              ? "Select one or more"
              : "Select one player"}
          </span>
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter roster"
              aria-label={`Filter ${title}`}
              className="w-40 border border-slate-300 bg-white py-1.5 pl-8 pr-12 text-xs text-arena placeholder:text-slate-400 focus:border-nba-blue focus:outline-none sm:w-52"
            />
            {query && (
              <button
                type="button"
                onClick={() => setQuery("")}
                className="absolute right-2 top-1/2 -translate-y-1/2 text-[11px] font-semibold text-slate-500 hover:text-arena"
              >
                Clear
              </button>
            )}
          </div>
        </div>
      </div>

      {/* Box-Score Roster Table */}
      {loading ? (
        <div className="flex h-60 items-center justify-center text-sm text-slate-500">
          Loading roster...
        </div>
      ) : filtered.length === 0 ? (
        <div className="flex h-40 items-center justify-center text-sm text-slate-500">
          No players match &ldquo;{query}&rdquo;. Clear the filter to see the
          full roster.
        </div>
      ) : (
        <div className="max-h-[430px] overflow-auto">
          <table className="w-full border-collapse text-left text-sm">
            <thead className="sticky top-0 z-10 border-b border-slate-200 bg-court text-xs font-semibold text-slate-600">
              <tr>
                <th className="w-9 py-2 pl-4 pr-1">
                  <span className="sr-only">Select</span>
                </th>
                <th className="py-2 pr-3">Player</th>
                <th className="py-2 px-2 text-right">Age</th>
                <th className="hidden py-2 px-2 text-right sm:table-cell">
                  PTS
                </th>
                <th className="hidden py-2 px-2 text-right sm:table-cell">
                  REB
                </th>
                <th className="hidden py-2 px-2 text-right sm:table-cell">
                  AST
                </th>
                <th className="py-2 px-2 text-right">Yrs</th>
                <th className="py-2 pl-2 pr-4 text-right">Salary</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filtered.map((p) => {
                const isSelected = selectedIds.includes(p.id);
                return (
                  <tr
                    key={p.id}
                    onClick={() => onToggle(p)}
                    role="button"
                    tabIndex={0}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault();
                        onToggle(p);
                      }
                    }}
                    className={`cursor-pointer transition-colors ${
                      isSelected
                        ? "bg-nba-blue/[0.07]"
                        : "hover:bg-muted/50"
                    }`}
                  >
                    <td className="py-2.5 pl-4 pr-1 align-middle">
                      <span
                        style={
                          isSelected
                            ? { backgroundColor: accentColor, borderColor: accentColor }
                            : undefined
                        }
                        className={`flex h-4 w-4 items-center justify-center border ${
                          isSelected
                            ? "text-white"
                            : "border-slate-300 bg-white text-transparent"
                        }`}
                      >
                        <Check className="h-3 w-3" />
                      </span>
                    </td>
                    <td className="py-2 pr-3">
                      <div className="flex items-baseline gap-2">
                        <span className="font-semibold text-arena">
                          {p.name}
                        </span>
                        <span className="text-xs font-semibold text-slate-500">
                          {p.position}
                        </span>
                      </div>
                      <div className="mt-0.5 text-xs text-slate-500">
                        {TIER_LABEL[p.potential_tier] || p.potential_tier}
                        <span className="sm:hidden">
                          {" "}
                          ({p.ppg.toFixed(1)} / {p.rpg.toFixed(1)} /{" "}
                          {p.apg.toFixed(1)})
                        </span>
                      </div>
                    </td>
                    <td className="py-2 px-2 text-right tabular-nums text-xs text-slate-600">
                      {p.age}
                    </td>
                    <td className="hidden py-2 px-2 text-right tabular-nums font-semibold text-arena sm:table-cell">
                      {p.ppg.toFixed(1)}
                    </td>
                    <td className="hidden py-2 px-2 text-right tabular-nums text-slate-600 sm:table-cell">
                      {p.rpg.toFixed(1)}
                    </td>
                    <td className="hidden py-2 px-2 text-right tabular-nums text-slate-600 sm:table-cell">
                      {p.apg.toFixed(1)}
                    </td>
                    <td className="py-2 px-2 text-right tabular-nums text-xs text-slate-600">
                      {p.contract_years_left}
                    </td>
                    <td className="py-2 pl-2 pr-4 text-right tabular-nums font-bold text-arena">
                      {formatMoney(p.salary_usd)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
