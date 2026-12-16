"use client";

import React, { useEffect, useMemo, useState } from "react";
import { ArrowRight, Check, Link2, Plus, Trash2 } from "lucide-react";
import { api, formatMoney } from "@/lib/api";
import type { CapThresholds, Player, TeamWithPayroll } from "@/lib/types";
import { TeamCrest } from "@/components/CourtBanner";
import { RosterPicker } from "@/components/RosterPicker";
import { SalaryCapBar } from "@/components/SalaryCapBar";

export interface MultiTeamSlot {
  teamId: number;
  goal: string;
  outgoingPlayers: Record<string, number>; // playerId -> destination teamId
  firsts: number;
  seconds: number;
  picksToTeamId: number;
}

interface MultiTeamTradePanelProps {
  allTeams: TeamWithPayroll[];
  slots: MultiTeamSlot[];
  thresholds: CapThresholds;
  copiedLink: boolean;
  onChangeSlots: React.Dispatch<React.SetStateAction<MultiTeamSlot[]>>;
  onAddTeam: () => void;
  onRemoveTeam: (index: number) => void;
  onCopyLink: () => void;
}

export function MultiTeamTradePanel({
  allTeams,
  slots,
  thresholds,
  copiedLink,
  onChangeSlots,
  onAddTeam,
  onRemoveTeam,
  onCopyLink,
}: MultiTeamTradePanelProps) {
  const [rosters, setRosters] = useState<Record<number, Player[]>>({});
  const [loadingIds, setLoadingIds] = useState<Record<number, boolean>>({});

  const teamById = useMemo(() => {
    const map = new Map<number, TeamWithPayroll>();
    for (const t of allTeams) map.set(t.id, t);
    return map;
  }, [allTeams]);

  const activeTeamIds = useMemo(
    () => slots.map((s) => s.teamId),
    [slots]
  );

  // Load rosters for any participating team not yet cached
  useEffect(() => {
    const missing = activeTeamIds.filter(
      (id) => id > 0 && !rosters[id] && !loadingIds[id]
    );
    if (missing.length === 0) return;

    missing.forEach((id) => {
      setLoadingIds((prev) => ({ ...prev, [id]: true }));
      api
        .getTeamPlayers(id)
        .then((res) => {
          setRosters((prev) => ({ ...prev, [id]: res.players }));
        })
        .catch(() => {})
        .finally(() => {
          setLoadingIds((prev) => ({ ...prev, [id]: false }));
        });
    });
  }, [activeTeamIds, rosters, loadingIds]);

  // Live outgoing & incoming salary totals for every team in the N-team graph
  const salaryLedger = useMemo(() => {
    const outgoing: Record<number, number> = {};
    const incoming: Record<number, number> = {};
    for (const s of slots) {
      outgoing[s.teamId] = 0;
      incoming[s.teamId] = 0;
    }

    for (const s of slots) {
      const roster = rosters[s.teamId] || [];
      const byId = new Map(roster.map((p) => [p.id, p]));
      for (const [pid, toTeamId] of Object.entries(s.outgoingPlayers)) {
        const p = byId.get(pid);
        if (!p) continue;
        outgoing[s.teamId] = (outgoing[s.teamId] || 0) + p.salary_usd;
        if (incoming[toTeamId] !== undefined) {
          incoming[toTeamId] += p.salary_usd;
        }
      }
    }
    return { outgoing, incoming };
  }, [slots, rosters]);

  const updateSlot = (
    idx: number,
    updater: (slot: MultiTeamSlot) => MultiTeamSlot
  ) => {
    onChangeSlots((prev) =>
      prev.map((slot, i) => (i === idx ? updater(slot) : slot))
    );
  };

  const canAddMore = slots.length < allTeams.length;

  return (
    <div className="space-y-4">
      {/* Multi-Team Summary & Controls Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 border border-slate-200 bg-white px-4 py-3">
        <div className="flex flex-wrap items-center gap-3">
          <span className="bg-arena px-2.5 py-1 font-display text-sm font-bold tracking-wide text-white">
            {slots.length}-team trade
          </span>
          {slots.map((s) => {
            const team = teamById.get(s.teamId);
            if (!team) return null;
            const delta =
              (salaryLedger.incoming[s.teamId] || 0) -
              (salaryLedger.outgoing[s.teamId] || 0);
            return (
              <div
                key={s.teamId}
                className="flex items-center gap-2 border border-slate-200 bg-court px-2.5 py-1 text-xs"
              >
                <TeamCrest
                  abbr={team.abbreviation}
                  primaryColor={team.primary_color}
                  secondaryColor={team.secondary_color}
                  size="sm"
                />
                <span className="font-bold text-arena">
                  {team.abbreviation}
                </span>
                <span
                  className={`tabular-nums font-semibold ${
                    delta > 0
                      ? "text-nba-red"
                      : delta < 0
                      ? "text-nba-green"
                      : "text-slate-500"
                  }`}
                >
                  {delta === 0
                    ? "$0"
                    : `${delta > 0 ? "+" : ""}${formatMoney(delta)}`}
                </span>
              </div>
            );
          })}
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={onCopyLink}
            className="inline-flex items-center gap-1.5 border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-arena transition-colors hover:border-nba-blue hover:text-nba-blue"
          >
            {copiedLink ? (
              <>
                <Check className="h-3.5 w-3.5 text-nba-green" />
                Link copied
              </>
            ) : (
              <>
                <Link2 className="h-3.5 w-3.5" />
                Share trade
              </>
            )}
          </button>

          {canAddMore && (
            <button
              type="button"
              onClick={onAddTeam}
              className="inline-flex items-center gap-1.5 bg-nba-blue px-3 py-1.5 text-xs font-semibold text-white transition-colors hover:bg-arena"
            >
              <Plus className="h-3.5 w-3.5" />
              Add team
            </button>
          )}
        </div>
      </div>

      {/* Responsive N-Team Grid */}
      <div className="grid gap-5 lg:grid-cols-2">
        {slots.map((slot, idx) => {
          const team = teamById.get(slot.teamId);
          const roster = rosters[slot.teamId] || [];
          const otherSlots = slots.filter((s) => s.teamId !== slot.teamId);
          const defaultDestId = otherSlots[0]?.teamId || 0;
          const selectedIds = Object.keys(slot.outgoingPlayers);
          const outSalary = salaryLedger.outgoing[slot.teamId] || 0;
          const inSalary = salaryLedger.incoming[slot.teamId] || 0;

          const availableTeamsForSlot = allTeams.filter(
            (t) => t.id === slot.teamId || !activeTeamIds.includes(t.id)
          );

          return (
            <div key={`${slot.teamId}-${idx}`} className="space-y-3">
              {/* Team Header + Goal + Remove */}
              <div className="flex flex-wrap items-center justify-between gap-2 border border-slate-200 bg-white px-4 py-2.5 text-xs">
                <div className="flex items-center gap-2">
                  <span className="bg-muted px-1.5 py-0.5 font-display text-xs font-bold text-slate-600">
                    T{idx + 1}
                  </span>
                  <select
                    value={slot.teamId}
                    onChange={(e) => {
                      const nextId = Number(e.target.value);
                      onChangeSlots((prev) =>
                        prev.map((s, i) => {
                          if (i === idx) {
                            return {
                              ...s,
                              teamId: nextId,
                              outgoingPlayers: {},
                            };
                          }
                          // Re-route any player/pick previously pointing to the old teamId
                          const updatedPlayers: Record<string, number> = {};
                          for (const [pid, dest] of Object.entries(
                            s.outgoingPlayers
                          )) {
                            updatedPlayers[pid] =
                              dest === slot.teamId ? nextId : dest;
                          }
                          return {
                            ...s,
                            outgoingPlayers: updatedPlayers,
                            picksToTeamId:
                              s.picksToTeamId === slot.teamId
                                ? nextId
                                : s.picksToTeamId,
                          };
                        })
                      );
                    }}
                    aria-label={`Select team ${idx + 1}`}
                    className="bg-transparent font-display text-base font-bold text-arena focus:outline-none"
                  >
                    {availableTeamsForSlot.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.abbreviation} ({t.name})
                      </option>
                    ))}
                  </select>
                </div>

                <div className="flex items-center gap-2">
                  <select
                    value={slot.goal}
                    onChange={(e) =>
                      updateSlot(idx, (s) => ({ ...s, goal: e.target.value }))
                    }
                    aria-label={`${team?.abbreviation || "Team"} goal`}
                    className="border border-slate-300 bg-court px-2 py-1 text-xs font-semibold text-arena focus:border-nba-blue focus:outline-none"
                  >
                    <option value="">
                      Auto ({team?.team_direction || "default"})
                    </option>
                    <option value="win_now">Win now</option>
                    <option value="rebuild_picks">Rebuild & picks</option>
                    <option value="clear_cap">Clear cap space</option>
                  </select>

                  {slots.length > 2 && (
                    <button
                      type="button"
                      onClick={() => onRemoveTeam(idx)}
                      title={`Remove ${team?.abbreviation || "team"}`}
                      className="p-1 text-slate-400 transition-colors hover:text-nba-red"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  )}
                </div>
              </div>

              {team && (
                <SalaryCapBar
                  teamAbbr={team.abbreviation}
                  teamColor={team.primary_color}
                  currentPayroll={team.total_payroll_usd}
                  postTradePayroll={
                    team.total_payroll_usd - outSalary + inSalary
                  }
                  thresholds={thresholds}
                  compact
                />
              )}

              <RosterPicker
                title={`${team?.abbreviation || `Team ${idx + 1}`} outgoing`}
                subtitle={`Out ${formatMoney(outSalary)} / In ${formatMoney(inSalary)}`}
                players={roster}
                selectedIds={selectedIds}
                multiSelect
                loading={Boolean(loadingIds[slot.teamId])}
                accentColor={team?.primary_color}
                onToggle={(p) =>
                  updateSlot(idx, (s) => {
                    const next = { ...s.outgoingPlayers };
                    if (next[p.id]) {
                      delete next[p.id];
                    } else {
                      next[p.id] = defaultDestId;
                    }
                    return { ...s, outgoingPlayers: next };
                  })
                }
              />

              {/* Destination Routing for Selected Players */}
              {selectedIds.length > 0 && (
                <div className="space-y-1.5 border border-nba-blue/25 bg-nba-blue/[0.04] px-3.5 py-2.5 text-xs">
                  <div className="font-semibold text-nba-blue">
                    Route outgoing players
                  </div>
                  {selectedIds.map((pid) => {
                    const p = roster.find((r) => r.id === pid);
                    if (!p) return null;
                    return (
                      <div
                        key={pid}
                        className="flex items-center justify-between gap-2"
                      >
                        <span className="truncate font-semibold text-arena">
                          {p.name}
                        </span>
                        <div className="flex shrink-0 items-center gap-1.5">
                          <ArrowRight className="h-3.5 w-3.5 text-slate-400" />
                          <select
                            value={slot.outgoingPlayers[pid] || defaultDestId}
                            onChange={(e) => {
                              const dest = Number(e.target.value);
                              updateSlot(idx, (s) => ({
                                ...s,
                                outgoingPlayers: {
                                  ...s.outgoingPlayers,
                                  [pid]: dest,
                                },
                              }));
                            }}
                            aria-label={`Destination team for ${p.name}`}
                            className="border border-slate-300 bg-white px-2 py-0.5 text-xs font-bold text-arena focus:border-nba-blue focus:outline-none"
                          >
                            {otherSlots.map((os) => {
                              const destTeam = teamById.get(os.teamId);
                              return (
                                <option key={os.teamId} value={os.teamId}>
                                  {destTeam?.abbreviation || `Team ${os.teamId}`}
                                </option>
                              );
                            })}
                          </select>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}

              {/* Draft Picks + Destination */}
              <div className="flex flex-wrap items-center justify-between gap-2 border border-slate-200 bg-white px-4 py-2.5 text-xs">
                <span className="font-semibold text-slate-700">
                  {team?.abbreviation} picks
                </span>
                <div className="flex flex-wrap items-center gap-3">
                  <label className="flex items-center gap-1 text-slate-600">
                    1st
                    <input
                      type="number"
                      min={0}
                      max={5}
                      value={slot.firsts}
                      onChange={(e) =>
                        updateSlot(idx, (s) => ({
                          ...s,
                          firsts: Number(e.target.value),
                        }))
                      }
                      className="w-11 border border-slate-300 bg-court px-1.5 py-0.5 text-center tabular-nums font-semibold text-arena"
                    />
                  </label>
                  <label className="flex items-center gap-1 text-slate-600">
                    2nd
                    <input
                      type="number"
                      min={0}
                      max={6}
                      value={slot.seconds}
                      onChange={(e) =>
                        updateSlot(idx, (s) => ({
                          ...s,
                          seconds: Number(e.target.value),
                        }))
                      }
                      className="w-11 border border-slate-300 bg-court px-1.5 py-0.5 text-center tabular-nums font-semibold text-arena"
                    />
                  </label>
                  {(slot.firsts > 0 || slot.seconds > 0) && (
                    <label className="flex items-center gap-1 text-slate-600">
                      <ArrowRight className="h-3 w-3 text-slate-400" />
                      <select
                        value={slot.picksToTeamId || defaultDestId}
                        onChange={(e) =>
                          updateSlot(idx, (s) => ({
                            ...s,
                            picksToTeamId: Number(e.target.value),
                          }))
                        }
                        aria-label={`${team?.abbreviation} picks destination`}
                        className="border border-slate-300 bg-court px-1.5 py-0.5 text-xs font-bold text-arena"
                      >
                        {otherSlots.map((os) => {
                          const destTeam = teamById.get(os.teamId);
                          return (
                            <option key={os.teamId} value={os.teamId}>
                              {destTeam?.abbreviation || `Team ${os.teamId}`}
                            </option>
                          );
                        })}
                      </select>
                    </label>
                  )}
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
