"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  ArrowLeftRight,
  Loader2,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Target,
  Tag,
} from "lucide-react";
import { api, APIError, formatMoney } from "@/lib/api";
import type {
  CapThresholds,
  DraftPick,
  EvaluateTradeResponse,
  FindTradesResponse,
  Player,
  TeamWithPayroll,
} from "@/lib/types";
import { RosterPicker } from "@/components/RosterPicker";
import { SalaryCapBar } from "@/components/SalaryCapBar";
import {
  DiscoveryResults,
  EvaluationResults,
} from "@/components/TradeResults";
import { VerificationGate } from "@/components/VerificationGate";

type TradeMode = "target" | "offer" | "evaluate";

export default function HomePage() {
  const [teams, setTeams] = useState<TeamWithPayroll[]>([]);
  const [thresholds, setThresholds] = useState<CapThresholds>({
    salary_cap_usd: 140_588_000,
    luxury_tax_usd: 170_814_000,
    first_apron_usd: 178_132_000,
  });
  const [loadingTeams, setLoadingTeams] = useState(true);

  const [mode, setMode] = useState<TradeMode>("target");
  const [myTeamId, setMyTeamId] = useState<number>(0);
  const [partnerTeamId, setPartnerTeamId] = useState<number>(0); // 0 = AI Suggest Best Fits in Mode 1b

  const [myRoster, setMyRoster] = useState<Player[]>([]);
  const [partnerRoster, setPartnerRoster] = useState<Player[]>([]);
  const [loadingMyRoster, setLoadingMyRoster] = useState(false);
  const [loadingPartnerRoster, setLoadingPartnerRoster] = useState(false);

  // Selections
  const [targetPlayerId, setTargetPlayerId] = useState<string>("");
  const [offeredPlayerId, setOfferedPlayerId] = useState<string>("");
  const [teamASelectedIds, setTeamASelectedIds] = useState<string[]>([]);
  const [teamBSelectedIds, setTeamBSelectedIds] = useState<string[]>([]);
  const [teamAFirsts, setTeamAFirsts] = useState(0);
  const [teamASeconds, setTeamASeconds] = useState(0);
  const [teamBFirsts, setTeamBFirsts] = useState(0);
  const [teamBSeconds, setTeamBSeconds] = useState(0);

  // Security Gate
  const [verified, setVerified] = useState(false);
  const [isVIP, setIsVIP] = useState(false);
  const [gateOpen, setGateOpen] = useState(false);

  // AI Results
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [discoveryResult, setDiscoveryResult] =
    useState<FindTradesResponse | null>(null);
  const [evalResult, setEvalResult] = useState<EvaluateTradeResponse | null>(
    null
  );

  // Initial load: teams + security status
  useEffect(() => {
    (async () => {
      try {
        const [teamsData, secStatus] = await Promise.all([
          api.getTeams(),
          api.getSecurityStatus(),
        ]);
        setTeams(teamsData.teams);
        setThresholds(teamsData.thresholds);
        setVerified(secStatus.verified);
        setIsVIP(Boolean(secStatus.vip));

        if (teamsData.teams.length >= 2) {
          const lal =
            teamsData.teams.find((t) => t.abbreviation === "LAL") ||
            teamsData.teams[0];
          const was =
            teamsData.teams.find((t) => t.abbreviation === "WAS") ||
            teamsData.teams[1];
          setMyTeamId(lal.id);
          setPartnerTeamId(was.id);
        }
      } catch (err) {
        setError(
          err instanceof Error
            ? err.message
            : "Failed to connect to bballtrade API. Is the Go backend running on port 8080?"
        );
      } finally {
        setLoadingTeams(false);
      }
    })();
  }, []);

  // Load My Team roster
  useEffect(() => {
    if (!myTeamId) return;
    setLoadingMyRoster(true);
    setOfferedPlayerId("");
    setTeamASelectedIds([]);
    api
      .getTeamPlayers(myTeamId)
      .then((res) => setMyRoster(res.players))
      .catch(() => setMyRoster([]))
      .finally(() => setLoadingMyRoster(false));
  }, [myTeamId]);

  // Load Partner Team roster
  useEffect(() => {
    if (!partnerTeamId) {
      setPartnerRoster([]);
      setTargetPlayerId("");
      setTeamBSelectedIds([]);
      return;
    }
    setLoadingPartnerRoster(true);
    setTargetPlayerId("");
    setTeamBSelectedIds([]);
    api
      .getTeamPlayers(partnerTeamId)
      .then((res) => setPartnerRoster(res.players))
      .catch(() => setPartnerRoster([]))
      .finally(() => setLoadingPartnerRoster(false));
  }, [partnerTeamId]);

  const myTeam = useMemo(
    () => teams.find((t) => t.id === myTeamId),
    [teams, myTeamId]
  );
  const partnerTeam = useMemo(
    () => teams.find((t) => t.id === partnerTeamId),
    [teams, partnerTeamId]
  );

  // Instant client-side salary preview for Mode 2
  const teamAOutSalary = useMemo(
    () =>
      myRoster
        .filter((p) => teamASelectedIds.includes(p.id))
        .reduce((acc, p) => acc + p.salary_usd, 0),
    [myRoster, teamASelectedIds]
  );
  const teamBOutSalary = useMemo(
    () =>
      partnerRoster
        .filter((p) => teamBSelectedIds.includes(p.id))
        .reduce((acc, p) => acc + p.salary_usd, 0),
    [partnerRoster, teamBSelectedIds]
  );

  const runAction = useCallback(async () => {
    if (!verified) {
      setGateOpen(true);
      return;
    }

    setSubmitting(true);
    setError(null);
    setDiscoveryResult(null);
    setEvalResult(null);

    try {
      if (mode === "target") {
        if (!myTeamId || !partnerTeamId || !targetPlayerId) {
          throw new Error("Select a Target Team and Target Player first.");
        }
        const res = await api.findByTarget({
          my_team_id: myTeamId,
          target_team_id: partnerTeamId,
          target_player_id: targetPlayerId,
        });
        setDiscoveryResult(res);
      } else if (mode === "offer") {
        if (!myTeamId || !offeredPlayerId) {
          throw new Error("Select a player from your team to shop.");
        }
        const res = await api.findByOffer({
          my_team_id: myTeamId,
          offered_player_id: offeredPlayerId,
          target_team_id: partnerTeamId > 0 ? partnerTeamId : undefined,
        });
        setDiscoveryResult(res);
      } else {
        if (
          !myTeamId ||
          !partnerTeamId ||
          teamASelectedIds.length === 0 ||
          teamBSelectedIds.length === 0
        ) {
          throw new Error(
            "Select at least one player from both teams to evaluate."
          );
        }
        const buildPicks = (firsts: number, seconds: number): DraftPick[] => {
          const out: DraftPick[] = [];
          if (firsts > 0)
            out.push({ round: 1, protection: "unprotected", count: firsts });
          if (seconds > 0) out.push({ round: 2, count: seconds });
          return out;
        };
        const res = await api.evaluateTrade({
          team_a_id: myTeamId,
          team_a_player_ids: teamASelectedIds,
          team_a_picks: buildPicks(teamAFirsts, teamASeconds),
          team_b_id: partnerTeamId,
          team_b_player_ids: teamBSelectedIds,
          team_b_picks: buildPicks(teamBFirsts, teamBSeconds),
        });
        setEvalResult(res);
      }
    } catch (err) {
      if (err instanceof APIError && err.status === 403) {
        setVerified(false);
        setGateOpen(true);
      }
      setError(err instanceof Error ? err.message : "Something went wrong");
    } finally {
      setSubmitting(false);
    }
  }, [
    verified,
    mode,
    myTeamId,
    partnerTeamId,
    targetPlayerId,
    offeredPlayerId,
    teamASelectedIds,
    teamBSelectedIds,
    teamAFirsts,
    teamASeconds,
    teamBFirsts,
    teamBSeconds,
  ]);

  const otherTeams = useMemo(
    () => teams.filter((t) => t.id !== myTeamId),
    [teams, myTeamId]
  );

  return (
    <div className="min-h-screen bg-court-950 text-slate-100">
      {/* Subtle Top Radial Glow */}
      <div
        className="pointer-events-none fixed inset-x-0 top-0 h-72 opacity-20 blur-3xl transition-colors duration-700"
        style={{
          background: `radial-gradient(ellipse at top, ${
            myTeam?.primary_color || "#38BDF8"
          }, transparent 70%)`,
        }}
      />

      {/* Top Navigation Bar */}
      <header className="sticky top-0 z-30 border-b border-slate-800/80 bg-court-950/85 backdrop-blur-md">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-4 py-3.5 sm:px-6">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-sky-500 to-indigo-600 font-black text-white shadow-lg shadow-sky-500/20">
              BB
            </div>
            <div>
              <h1 className="text-base font-extrabold tracking-tight text-white">
                bballtrade
              </h1>
              <p className="text-[11px] text-slate-400">
                AI NBA Trade Simulator · Gemini + Cap Engine
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-3">
            {/* Global My Team Selector */}
            <div className="flex items-center gap-2 rounded-xl border border-slate-800 bg-court-900 px-3 py-1.5">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                My Team
              </span>
              {myTeam && (
                <span
                  className="h-2.5 w-2.5 rounded-full"
                  style={{ backgroundColor: myTeam.primary_color }}
                />
              )}
              <select
                value={myTeamId}
                onChange={(e) => {
                  const nextId = Number(e.target.value);
                  setMyTeamId(nextId);
                  if (nextId === partnerTeamId) {
                    const alt = teams.find((t) => t.id !== nextId);
                    setPartnerTeamId(alt ? alt.id : 0);
                  }
                }}
                disabled={loadingTeams}
                className="bg-transparent text-xs font-bold text-white focus:outline-none"
              >
                {teams.map((t) => (
                  <option
                    key={t.id}
                    value={t.id}
                    className="bg-slate-900 text-white"
                  >
                    {t.abbreviation} — {t.name}
                  </option>
                ))}
              </select>
            </div>

            {/* Human Verification Pill */}
            <button
              type="button"
              onClick={() => setGateOpen(true)}
              className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-semibold transition ${
                verified
                  ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-300"
                  : "border-amber-500/40 bg-amber-500/10 text-amber-300 hover:bg-amber-500/20"
              }`}
            >
              {verified ? (
                <>
                  <ShieldCheck className="h-4 w-4" />
                  {isVIP ? "VIP Pass Active" : "Verified Human"}
                </>
              ) : (
                <>
                  <ShieldAlert className="h-4 w-4" />
                  Verify to Use AI
                </>
              )}
            </button>
          </div>
        </div>
      </header>

      <main className="relative mx-auto max-w-7xl space-y-6 px-4 py-6 sm:px-6">
        {/* Mode Switcher Tabs */}
        <div className="grid gap-2 rounded-2xl border border-slate-800 bg-court-900/80 p-1.5 sm:grid-cols-3">
          {[
            {
              id: "target" as TradeMode,
              icon: Target,
              title: "Target a Player",
              desc: "Pick a star you want → AI builds offers from your roster",
            },
            {
              id: "offer" as TradeMode,
              icon: Tag,
              title: "Shop My Player",
              desc: "Offer your player → AI finds best partner teams & returns",
            },
            {
              id: "evaluate" as TradeMode,
              icon: ArrowLeftRight,
              title: "Trade Machine",
              desc: "Compare 2 teams' packages + draft picks + salary cap math",
            },
          ].map((tab) => {
            const Icon = tab.icon;
            const active = mode === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => {
                  setMode(tab.id);
                  setError(null);
                  setDiscoveryResult(null);
                  setEvalResult(null);
                  if (tab.id !== "offer" && partnerTeamId === 0 && otherTeams[0]) {
                    setPartnerTeamId(otherTeams[0].id);
                  }
                }}
                className={`flex items-start gap-3 rounded-xl p-3 text-left transition ${
                  active
                    ? "bg-gradient-to-br from-sky-500/20 to-indigo-500/15 text-white ring-1 ring-sky-500/40"
                    : "text-slate-400 hover:bg-slate-800/50 hover:text-slate-200"
                }`}
              >
                <Icon
                  className={`mt-0.5 h-5 w-5 shrink-0 ${
                    active ? "text-sky-400" : "text-slate-500"
                  }`}
                />
                <div>
                  <div className="text-sm font-bold">{tab.title}</div>
                  <div className="text-[11px] leading-snug text-slate-400">
                    {tab.desc}
                  </div>
                </div>
              </button>
            );
          })}
        </div>

        {/* My Team Cap Bar */}
        {myTeam && mode !== "evaluate" && (
          <SalaryCapBar
            teamAbbr={myTeam.abbreviation}
            teamColor={myTeam.primary_color}
            currentPayroll={myTeam.total_payroll_usd}
            thresholds={thresholds}
            warnings={myTeam.cap_warnings}
          />
        )}

        {/* MODE 1A: TARGET-FIRST */}
        {mode === "target" && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-court-900 p-4">
              <div>
                <div className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                  Step 1 · Select Target Team
                </div>
                <p className="text-xs text-slate-500">
                  Choose the franchise that currently owns the player you want.
                </p>
              </div>
              <select
                value={partnerTeamId}
                onChange={(e) => setPartnerTeamId(Number(e.target.value))}
                className="rounded-xl border border-slate-700 bg-court-950 px-3.5 py-2 text-sm font-semibold text-white focus:border-sky-500 focus:outline-none"
              >
                {otherTeams.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.abbreviation} — {t.name} (
                    {formatMoney(t.total_payroll_usd)})
                  </option>
                ))}
              </select>
            </div>

            <RosterPicker
              title={`Step 2 · Pick Target Player from ${
                partnerTeam?.name || "Target Team"
              }`}
              players={partnerRoster}
              selectedIds={targetPlayerId ? [targetPlayerId] : []}
              loading={loadingPartnerRoster}
              accentColor={partnerTeam?.primary_color}
              onToggle={(p) =>
                setTargetPlayerId((prev) => (prev === p.id ? "" : p.id))
              }
            />
          </div>
        )}

        {/* MODE 1B: OFFER-FIRST */}
        {mode === "offer" && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-court-900 p-4">
              <div>
                <div className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                  Partner Team Preference
                </div>
                <p className="text-xs text-slate-500">
                  Let Gemini pick the 3 best-fit teams across the NBA, or lock
                  in one specific partner.
                </p>
              </div>
              <select
                value={partnerTeamId}
                onChange={(e) => setPartnerTeamId(Number(e.target.value))}
                className="rounded-xl border border-slate-700 bg-court-950 px-3.5 py-2 text-sm font-semibold text-white focus:border-sky-500 focus:outline-none"
              >
                <option value={0}>
                  ✨ AI Suggest Best Partner Teams (League-Wide)
                </option>
                {otherTeams.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.abbreviation} — {t.name}
                  </option>
                ))}
              </select>
            </div>

            <RosterPicker
              title={`Pick a Player from ${myTeam?.name || "My Team"} to Shop`}
              players={myRoster}
              selectedIds={offeredPlayerId ? [offeredPlayerId] : []}
              loading={loadingMyRoster}
              accentColor={myTeam?.primary_color}
              onToggle={(p) =>
                setOfferedPlayerId((prev) => (prev === p.id ? "" : p.id))
              }
            />
          </div>
        )}

        {/* MODE 2: HEAD-TO-HEAD TRADE MACHINE */}
        {mode === "evaluate" && (
          <div className="space-y-4">
            <div className="grid gap-4 lg:grid-cols-2">
              {/* Team A Panel */}
              <div className="space-y-3">
                {myTeam && (
                  <SalaryCapBar
                    teamAbbr={myTeam.abbreviation}
                    teamColor={myTeam.primary_color}
                    currentPayroll={myTeam.total_payroll_usd}
                    postTradePayroll={
                      myTeam.total_payroll_usd - teamAOutSalary + teamBOutSalary
                    }
                    thresholds={thresholds}
                    compact
                  />
                )}
                <RosterPicker
                  title={`${myTeam?.abbreviation || "Team A"} Sends (${formatMoney(
                    teamAOutSalary
                  )})`}
                  players={myRoster}
                  selectedIds={teamASelectedIds}
                  multiSelect
                  loading={loadingMyRoster}
                  accentColor={myTeam?.primary_color}
                  onToggle={(p) =>
                    setTeamASelectedIds((prev) =>
                      prev.includes(p.id)
                        ? prev.filter((id) => id !== p.id)
                        : [...prev, p.id]
                    )
                  }
                />
                {/* Draft Pick Counters A */}
                <div className="flex items-center justify-between rounded-xl border border-slate-800 bg-court-900 px-4 py-2.5 text-xs">
                  <span className="font-semibold text-slate-300">
                    {myTeam?.abbreviation} Adds Draft Picks:
                  </span>
                  <div className="flex items-center gap-3">
                    <label className="flex items-center gap-1.5 text-slate-400">
                      1st Rd
                      <input
                        type="number"
                        min={0}
                        max={5}
                        value={teamAFirsts}
                        onChange={(e) => setTeamAFirsts(Number(e.target.value))}
                        className="w-12 rounded border border-slate-700 bg-court-950 px-2 py-1 text-center font-mono text-white"
                      />
                    </label>
                    <label className="flex items-center gap-1.5 text-slate-400">
                      2nd Rd
                      <input
                        type="number"
                        min={0}
                        max={6}
                        value={teamASeconds}
                        onChange={(e) =>
                          setTeamASeconds(Number(e.target.value))
                        }
                        className="w-12 rounded border border-slate-700 bg-court-950 px-2 py-1 text-center font-mono text-white"
                      />
                    </label>
                  </div>
                </div>
              </div>

              {/* Team B Panel */}
              <div className="space-y-3">
                <div className="flex items-center justify-between rounded-xl border border-slate-800 bg-court-900 px-3.5 py-2">
                  <span className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                    Trade Partner (Team B)
                  </span>
                  <select
                    value={partnerTeamId}
                    onChange={(e) => setPartnerTeamId(Number(e.target.value))}
                    className="bg-transparent text-xs font-bold text-white focus:outline-none"
                  >
                    {otherTeams.map((t) => (
                      <option
                        key={t.id}
                        value={t.id}
                        className="bg-slate-900 text-white"
                      >
                        {t.abbreviation} — {t.name}
                      </option>
                    ))}
                  </select>
                </div>

                {partnerTeam && (
                  <SalaryCapBar
                    teamAbbr={partnerTeam.abbreviation}
                    teamColor={partnerTeam.primary_color}
                    currentPayroll={partnerTeam.total_payroll_usd}
                    postTradePayroll={
                      partnerTeam.total_payroll_usd -
                      teamBOutSalary +
                      teamAOutSalary
                    }
                    thresholds={thresholds}
                    compact
                  />
                )}

                <RosterPicker
                  title={`${
                    partnerTeam?.abbreviation || "Team B"
                  } Sends (${formatMoney(teamBOutSalary)})`}
                  players={partnerRoster}
                  selectedIds={teamBSelectedIds}
                  multiSelect
                  loading={loadingPartnerRoster}
                  accentColor={partnerTeam?.primary_color}
                  onToggle={(p) =>
                    setTeamBSelectedIds((prev) =>
                      prev.includes(p.id)
                        ? prev.filter((id) => id !== p.id)
                        : [...prev, p.id]
                    )
                  }
                />

                {/* Draft Pick Counters B */}
                <div className="flex items-center justify-between rounded-xl border border-slate-800 bg-court-900 px-4 py-2.5 text-xs">
                  <span className="font-semibold text-slate-300">
                    {partnerTeam?.abbreviation} Adds Draft Picks:
                  </span>
                  <div className="flex items-center gap-3">
                    <label className="flex items-center gap-1.5 text-slate-400">
                      1st Rd
                      <input
                        type="number"
                        min={0}
                        max={5}
                        value={teamBFirsts}
                        onChange={(e) => setTeamBFirsts(Number(e.target.value))}
                        className="w-12 rounded border border-slate-700 bg-court-950 px-2 py-1 text-center font-mono text-white"
                      />
                    </label>
                    <label className="flex items-center gap-1.5 text-slate-400">
                      2nd Rd
                      <input
                        type="number"
                        min={0}
                        max={6}
                        value={teamBSeconds}
                        onChange={(e) =>
                          setTeamBSeconds(Number(e.target.value))
                        }
                        className="w-12 rounded border border-slate-700 bg-court-950 px-2 py-1 text-center font-mono text-white"
                      />
                    </label>
                  </div>
                </div>
              </div>
            </div>
          </div>
        )}

        {/* Primary Action CTA */}
        <div className="flex flex-col items-center gap-3">
          {error && (
            <div className="w-full rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-center text-xs text-rose-300">
              {error}
            </div>
          )}

          <button
            type="button"
            onClick={runAction}
            disabled={submitting}
            className="inline-flex w-full max-w-md items-center justify-center gap-2 rounded-2xl bg-gradient-to-r from-sky-500 via-blue-600 to-indigo-600 px-6 py-3.5 text-sm font-bold text-white shadow-xl shadow-sky-500/20 transition hover:brightness-110 disabled:opacity-50"
          >
            {submitting ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" />
                Consulting AI General Manager...
              </>
            ) : (
              <>
                <Sparkles className="h-4 w-4" />
                {mode === "target"
                  ? "Find Possible Trade Packages"
                  : mode === "offer"
                  ? "Find Realistic Return Packages"
                  : "Evaluate Trade & Draft Pick Balance"}
              </>
            )}
          </button>
        </div>

        {/* AI Output Panels */}
        {discoveryResult && <DiscoveryResults data={discoveryResult} />}
        {evalResult && <EvaluationResults data={evalResult} />}
      </main>

      <VerificationGate
        open={gateOpen}
        onClose={() => setGateOpen(false)}
        onVerified={(_expiresAt, vip) => {
          setVerified(true);
          setIsVIP(vip);
          setGateOpen(false);
        }}
      />
    </div>
  );
}
