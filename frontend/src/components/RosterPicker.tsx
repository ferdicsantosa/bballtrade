"use client";

import React, { useMemo, useState } from "react";
import { Check, Search } from "lucide-react";
import { formatMoney } from "@/lib/api";
import type { Player } from "@/lib/types";

interface RosterPickerProps {
  title: string;
  players: Player[];
  selectedIds: string[];
  multiSelect?: boolean;
  loading?: boolean;
  accentColor?: string;
  onToggle: (player: Player) => void;
}

const TIER_STYLES: Record<string, string> = {
  superstar: "bg-amber-500/20 text-amber-300 border-amber-500/40",
  all_star: "bg-purple-500/20 text-purple-300 border-purple-500/40",
  high_upside: "bg-emerald-500/20 text-emerald-300 border-emerald-500/40",
  starter: "bg-sky-500/20 text-sky-300 border-sky-500/40",
  role_player: "bg-slate-700/60 text-slate-300 border-slate-600/60",
  veteran: "bg-slate-800 text-slate-400 border-slate-700",
};

export function RosterPicker({
  title,
  players,
  selectedIds,
  multiSelect = false,
  loading = false,
  accentColor = "#38BDF8",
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
    <div className="flex flex-col rounded-2xl border border-slate-800 bg-court-900/90 p-4">
      <div className="mb-3 flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-white">{title}</h3>
        <span className="text-xs text-slate-400">
          {selectedIds.length > 0
            ? `${selectedIds.length} selected`
            : multiSelect
            ? "Select 1+ players"
            : "Select 1 player"}
        </span>
      </div>

      <div className="relative mb-3">
        <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500" />
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Filter by name, position (PG, C)..."
          className="w-full rounded-xl border border-slate-800 bg-court-950 py-2 pl-9 pr-3 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
        />
      </div>

      {loading ? (
        <div className="flex h-64 items-center justify-center text-xs text-slate-400">
          Loading roster...
        </div>
      ) : filtered.length === 0 ? (
        <div className="flex h-40 items-center justify-center text-xs text-slate-500">
          No players match your filter.
        </div>
      ) : (
        <div className="max-h-[420px] space-y-2 overflow-y-auto pr-1">
          {filtered.map((p) => {
            const isSelected = selectedIds.includes(p.id);
            const tierStyle =
              TIER_STYLES[p.potential_tier] || TIER_STYLES.role_player;

            return (
              <button
                key={p.id}
                type="button"
                onClick={() => onToggle(p)}
                style={
                  isSelected
                    ? { borderColor: accentColor }
                    : undefined
                }
                className={`group flex w-full items-center justify-between gap-3 rounded-xl border p-3 text-left transition ${
                  isSelected
                    ? "bg-slate-800/90 shadow-md"
                    : "border-slate-800/80 bg-court-950/60 hover:border-slate-700 hover:bg-slate-900/80"
                }`}
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-sm font-semibold text-white">
                      {p.name}
                    </span>
                    <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-bold text-slate-300">
                      {p.position}
                    </span>
                    <span className="text-[11px] text-slate-400">
                      Age {p.age}
                    </span>
                  </div>

                  <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px] text-slate-400">
                    <span className="font-mono text-slate-200">
                      {p.ppg.toFixed(1)} PTS · {p.rpg.toFixed(1)} REB ·{" "}
                      {p.apg.toFixed(1)} AST
                    </span>
                    <span
                      className={`rounded-full border px-2 py-0.5 text-[10px] font-medium capitalize ${tierStyle}`}
                    >
                      {p.potential_tier.replace("_", " ")}
                    </span>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-3">
                  <div className="text-right">
                    <div className="font-mono text-sm font-bold text-emerald-300">
                      {formatMoney(p.salary_usd)}
                    </div>
                    <div className="text-[10px] text-slate-500">
                      {p.contract_years_left} yr
                      {p.contract_years_left > 1 ? "s" : ""} left · Val{" "}
                      {p.market_value}
                    </div>
                  </div>
                  <div
                    className={`flex h-5 w-5 items-center justify-center rounded-md border transition ${
                      isSelected
                        ? "border-sky-400 bg-sky-500 text-white"
                        : "border-slate-700 bg-slate-900 text-transparent group-hover:border-slate-500"
                    }`}
                  >
                    <Check className="h-3.5 w-3.5" />
                  </div>
                </div>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
