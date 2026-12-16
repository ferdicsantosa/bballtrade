"use client";

import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowLeftRight,
  Check,
  Clock,
  Link2,
  Loader2,
  Plus,
  ShieldAlert,
  ShieldCheck,
  X,
} from "lucide-react";
import { api, APIError, formatMoney } from "@/lib/api";
import {
  buildShareUrl,
  decodeShareableTrade,
  type ShareableTeamEntry,
} from "@/lib/shareLink";
import type {
  CapThresholds,
  DraftPick,
  EvaluateTradeResponse,
  FindTradesResponse,
  Player,
  TeamWithPayroll,
} from "@/lib/types";
import { CourtBanner, TeamCrest } from "@/components/CourtBanner";
import {
  MultiTeamTradePanel,
  type MultiTeamSlot,
} from "@/components/MultiTeamTradePanel";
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
    second_apron_usd: 188_931_000,
  });
  const [loadingTeams, setLoadingTeams] = useState(true);

  const [mode, setMode] = useState<TradeMode>("evaluate");
  const [myTeamId, setMyTeamId] = useState<number>(0);
  const [partnerTeamId, setPartnerTeamId] = useState<number>(0);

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
  const [teamAGoal, setTeamAGoal] = useState("");
  const [teamBGoal, setTeamBGoal] = useState("");
  const [multiSlots, setMultiSlots] = useState<MultiTeamSlot[]>([]);
  const [copiedLink, setCopiedLink] = useState(false);
  const pendingHydrateRef = useRef<{ aIds?: string[]; bIds?: string[] } | null>(
    null
  );

  // Security Gate
  const [verified, setVerified] = useState(false);
  const [isVIP, setIsVIP] = useState(false);
  const [gateOpen, setGateOpen] = useState(false);

  // AI Results & Request Control
  const [submitting, setSubmitting] = useState(false);
  const [elapsedSec, setElapsedSec] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [discoveryResult, setDiscoveryResult] =
    useState<FindTradesResponse | null>(null);
  const [evalResult, setEvalResult] = useState<EvaluateTradeResponse | null>(
    null
  );
  const abortRef = useRef<AbortController | null>(null);

  // Track elapsed seconds while waiting on AI evaluation
  useEffect(() => {
    if (!submitting) {
      setElapsedSec(0);
      return;
    }
    const started = Date.now();
    const timer = setInterval(() => {
      setElapsedSec(Math.floor((Date.now() - started) / 1000));
    }, 1000);
    return () => clearInterval(timer);
  }, [submitting]);

  const cancelRequest = useCallback(() => {
    if (abortRef.current) {
      abortRef.current.abort();
      abortRef.current = null;
    }
    setSubmitting(false);
    setError("Trade request cancelled.");
  }, []);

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
          const teamByAbbr = new Map(
            teamsData.teams.map((t) => [t.abbreviation.toUpperCase(), t])
          );
          const sharedRaw =
            typeof window !== "undefined"
              ? new URLSearchParams(window.location.search).get("t")
              : null;
          const decoded = sharedRaw ? decodeShareableTrade(sharedRaw) : null;

          if (decoded && decoded.length === 2) {
            const tA = teamByAbbr.get(decoded[0].abbr);
            const tB = teamByAbbr.get(decoded[1].abbr);
            if (tA && tB && tA.id !== tB.id) {
              setMode("evaluate");
              pendingHydrateRef.current = {
                aIds: decoded[0].players.map((p) => p.id),
                bIds: decoded[1].players.map((p) => p.id),
              };
              setMyTeamId(tA.id);
              setPartnerTeamId(tB.id);
              setTeamAFirsts(decoded[0].firsts);
              setTeamASeconds(decoded[0].seconds);
              setTeamAGoal(decoded[0].goal);
              setTeamBFirsts(decoded[1].firsts);
              setTeamBSeconds(decoded[1].seconds);
              setTeamBGoal(decoded[1].goal);
              return;
            }
          } else if (decoded && decoded.length >= 3) {
            const resolved = decoded
              .map((entry) => ({ entry, team: teamByAbbr.get(entry.abbr) }))
              .filter(
                (item): item is { entry: ShareableTeamEntry; team: TeamWithPayroll } =>
                  Boolean(item.team)
              );
            if (resolved.length >= 3) {
              setMode("evaluate");
              setMyTeamId(resolved[0].team.id);
              setPartnerTeamId(resolved[1].team.id);
              const hydratedSlots: MultiTeamSlot[] = resolved.map(
                ({ entry, team }, idx) => {
                  const fallbackDest =
                    resolved[(idx + 1) % resolved.length].team.id;
                  const outgoingPlayers: Record<string, number> = {};
                  for (const p of entry.players) {
                    const destTeam = p.toAbbr
                      ? teamByAbbr.get(p.toAbbr)
                      : undefined;
                    outgoingPlayers[p.id] =
                      destTeam && destTeam.id !== team.id
                        ? destTeam.id
                        : fallbackDest;
                  }
                  const picksDestTeam = entry.picksToAbbr
                    ? teamByAbbr.get(entry.picksToAbbr)
                    : undefined;
                  return {
                    teamId: team.id,
                    goal: entry.goal,
                    outgoingPlayers,
                    firsts: entry.firsts,
                    seconds: entry.seconds,
                    picksToTeamId:
                      picksDestTeam && picksDestTeam.id !== team.id
                        ? picksDestTeam.id
                        : fallbackDest,
                  };
                }
              );
              setMultiSlots(hydratedSlots);
              return;
            }
          }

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
            : "Could not reach the bballtrade API. Start the backend server on port 8080 and reload."
        );
      } finally {
        setLoadingTeams(false);
      }
    })();
  }, []);

  useEffect(() => {
    if (!myTeamId) return;
    setLoadingMyRoster(true);
    setOfferedPlayerId("");
    const pendingA = pendingHydrateRef.current?.aIds;
    if (pendingA) {
      pendingHydrateRef.current = {
        ...pendingHydrateRef.current,
        aIds: undefined,
      };
      setTeamASelectedIds(pendingA);
    } else {
      setTeamASelectedIds([]);
    }
    api
      .getTeamPlayers(myTeamId)
      .then((res) => setMyRoster(res.players))
      .catch(() => setMyRoster([]))
      .finally(() => setLoadingMyRoster(false));
  }, [myTeamId]);

  useEffect(() => {
    if (!partnerTeamId) {
      setPartnerRoster([]);
      setTargetPlayerId("");
      setTeamBSelectedIds([]);
      return;
    }
    setLoadingPartnerRoster(true);
    setTargetPlayerId("");
    const pendingB = pendingHydrateRef.current?.bIds;
    if (pendingB) {
      pendingHydrateRef.current = {
        ...pendingHydrateRef.current,
        bIds: undefined,
      };
      setTeamBSelectedIds(pendingB);
    } else {
      setTeamBSelectedIds([]);
    }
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

  const isMultiTeamMode = multiSlots.length >= 3;

  const addTeamToTrade = useCallback(() => {
    if (teams.length < 3) return;
    if (multiSlots.length === 0) {
      if (!myTeamId || !partnerTeamId) return;
      const thirdTeam = teams.find(
        (t) => t.id !== myTeamId && t.id !== partnerTeamId
      );
      if (!thirdTeam) return;

      const aPlayers: Record<string, number> = {};
      for (const id of teamASelectedIds) aPlayers[id] = partnerTeamId;
      const bPlayers: Record<string, number> = {};
      for (const id of teamBSelectedIds) bPlayers[id] = myTeamId;

      setMultiSlots([
        {
          teamId: myTeamId,
          goal: teamAGoal,
          outgoingPlayers: aPlayers,
          firsts: teamAFirsts,
          seconds: teamASeconds,
          picksToTeamId: partnerTeamId,
        },
        {
          teamId: partnerTeamId,
          goal: teamBGoal,
          outgoingPlayers: bPlayers,
          firsts: teamBFirsts,
          seconds: teamBSeconds,
          picksToTeamId: myTeamId,
        },
        {
          teamId: thirdTeam.id,
          goal: "",
          outgoingPlayers: {},
          firsts: 0,
          seconds: 0,
          picksToTeamId: myTeamId,
        },
      ]);
      setEvalResult(null);
      return;
    }

    const usedIds = new Set(multiSlots.map((s) => s.teamId));
    const nextTeam = teams.find((t) => !usedIds.has(t.id));
    if (!nextTeam) return;
    setMultiSlots((prev) => [
      ...prev,
      {
        teamId: nextTeam.id,
        goal: "",
        outgoingPlayers: {},
        firsts: 0,
        seconds: 0,
        picksToTeamId: prev[0].teamId,
      },
    ]);
  }, [
    teams,
    multiSlots,
    myTeamId,
    partnerTeamId,
    teamASelectedIds,
    teamBSelectedIds,
    teamAGoal,
    teamBGoal,
    teamAFirsts,
    teamASeconds,
    teamBFirsts,
    teamBSeconds,
  ]);

  const removeTeamFromTrade = useCallback((removeIdx: number) => {
    setMultiSlots((prev) => {
      const removed = prev[removeIdx];
      const next = prev.filter((_, i) => i !== removeIdx);
      if (next.length <= 2) {
        // Return cleanly to 2-team mode
        return [];
      }
      return next.map((slot, i) => {
        const fallbackDest = next[(i + 1) % next.length].teamId;
        const cleanedPlayers: Record<string, number> = {};
        for (const [pid, dest] of Object.entries(slot.outgoingPlayers)) {
          cleanedPlayers[pid] =
            dest === removed.teamId ? fallbackDest : dest;
        }
        return {
          ...slot,
          outgoingPlayers: cleanedPlayers,
          picksToTeamId:
            slot.picksToTeamId === removed.teamId
              ? fallbackDest
              : slot.picksToTeamId,
        };
      });
    });
    setEvalResult(null);
  }, []);

  const copyShareLink = useCallback(async () => {
    const teamById = new Map(teams.map((t) => [t.id, t]));
    let entries: ShareableTeamEntry[] = [];

    if (multiSlots.length >= 3) {
      entries = multiSlots.map((slot) => {
        const team = teamById.get(slot.teamId);
        const picksDest = teamById.get(slot.picksToTeamId);
        return {
          abbr: team?.abbreviation || "",
          goal: slot.goal,
          firsts: slot.firsts,
          seconds: slot.seconds,
          picksToAbbr: picksDest?.abbreviation,
          players: Object.entries(slot.outgoingPlayers).map(([id, toId]) => ({
            id,
            toAbbr: teamById.get(toId)?.abbreviation,
          })),
        };
      });
    } else if (myTeam && partnerTeam) {
      entries = [
        {
          abbr: myTeam.abbreviation,
          goal: teamAGoal,
          firsts: teamAFirsts,
          seconds: teamASeconds,
          players: teamASelectedIds.map((id) => ({ id })),
        },
        {
          abbr: partnerTeam.abbreviation,
          goal: teamBGoal,
          firsts: teamBFirsts,
          seconds: teamBSeconds,
          players: teamBSelectedIds.map((id) => ({ id })),
        },
      ];
    }

    if (entries.length < 2) return;
    const shareUrl = buildShareUrl(entries);
    try {
      await navigator.clipboard.writeText(shareUrl);
    } catch {
      window.history.replaceState(null, "", shareUrl);
    }
    setCopiedLink(true);
    setTimeout(() => setCopiedLink(false), 2500);
  }, [
    teams,
    multiSlots,
    myTeam,
    partnerTeam,
    teamAGoal,
    teamBGoal,
    teamAFirsts,
    teamASeconds,
    teamBFirsts,
    teamBSeconds,
    teamASelectedIds,
    teamBSelectedIds,
  ]);

  const runAction = useCallback(async () => {
    if (!verified) {
      setGateOpen(true);
      return;
    }

    // Abort any previous in-flight request before starting a new one
    if (abortRef.current) {
      abortRef.current.abort();
    }
    const controller = new AbortController();
    abortRef.current = controller;

    setSubmitting(true);
    setError(null);
    setDiscoveryResult(null);
    setEvalResult(null);

    try {
      if (mode === "target") {
        if (!myTeamId || !partnerTeamId || !targetPlayerId) {
          throw new Error(
            "Choose a target team and select one player before searching."
          );
        }
        const res = await api.findByTarget(
          {
            my_team_id: myTeamId,
            target_team_id: partnerTeamId,
            target_player_id: targetPlayerId,
          },
          controller.signal
        );
        setDiscoveryResult(res);
      } else if (mode === "offer") {
        if (!myTeamId || !offeredPlayerId) {
          throw new Error("Select a player from your roster to shop.");
        }
        const res = await api.findByOffer(
          {
            my_team_id: myTeamId,
            offered_player_id: offeredPlayerId,
            target_team_id: partnerTeamId > 0 ? partnerTeamId : undefined,
          },
          controller.signal
        );
        setDiscoveryResult(res);
      } else if (multiSlots.length >= 3) {
        const totalPlayers = multiSlots.reduce(
          (acc, s) => acc + Object.keys(s.outgoingPlayers).length,
          0
        );
        if (totalPlayers < 2) {
          throw new Error(
            "Select at least 2 players across the participating teams to evaluate this multi-team trade."
          );
        }
        const payloadTeams = multiSlots.map((slot, idx) => {
          const fallbackDest =
            multiSlots[(idx + 1) % multiSlots.length].teamId;
          const outgoing_players = Object.entries(slot.outgoingPlayers).map(
            ([player_id, to_team_id]) => ({
              player_id,
              to_team_id: to_team_id || fallbackDest,
            })
          );
          const outgoing_picks: {
            round: 1 | 2;
            protection?: string;
            count: number;
            to_team_id: number;
          }[] = [];
          if (slot.firsts > 0) {
            outgoing_picks.push({
              round: 1,
              protection: "unprotected",
              count: slot.firsts,
              to_team_id: slot.picksToTeamId || fallbackDest,
            });
          }
          if (slot.seconds > 0) {
            outgoing_picks.push({
              round: 2,
              count: slot.seconds,
              to_team_id: slot.picksToTeamId || fallbackDest,
            });
          }
          return {
            team_id: slot.teamId,
            goal: slot.goal || undefined,
            outgoing_players,
            outgoing_picks,
          };
        });
        const res = await api.evaluateTrade(
          { teams: payloadTeams },
          controller.signal
        );
        setEvalResult(res);
      } else {
        if (
          !myTeamId ||
          !partnerTeamId ||
          teamASelectedIds.length === 0 ||
          teamBSelectedIds.length === 0
        ) {
          throw new Error(
            "Select at least one player on both rosters to evaluate the trade."
          );
        }
        const buildPicks = (firsts: number, seconds: number): DraftPick[] => {
          const out: DraftPick[] = [];
          if (firsts > 0)
            out.push({ round: 1, protection: "unprotected", count: firsts });
          if (seconds > 0) out.push({ round: 2, count: seconds });
          return out;
        };
        const res = await api.evaluateTrade(
          {
            team_a_id: myTeamId,
            team_a_player_ids: teamASelectedIds,
            team_a_picks: buildPicks(teamAFirsts, teamASeconds),
            team_a_goal: teamAGoal || undefined,
            team_b_id: partnerTeamId,
            team_b_player_ids: teamBSelectedIds,
            team_b_picks: buildPicks(teamBFirsts, teamBSeconds),
            team_b_goal: teamBGoal || undefined,
          },
          controller.signal
        );
        setEvalResult(res);
      }
    } catch (err) {
      if (err instanceof DOMException && err.name === "AbortError") {
        return;
      }
      if (err instanceof APIError && err.status === 403) {
        setVerified(false);
        setGateOpen(true);
      }
      setError(
        err instanceof Error
          ? err.message
          : "Trade request failed. Try again in a moment."
      );
    } finally {
      if (abortRef.current === controller) {
        abortRef.current = null;
      }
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
    teamAGoal,
    teamBGoal,
    multiSlots,
  ]);

  const otherTeams = useMemo(
    () => teams.filter((t) => t.id !== myTeamId),
    [teams, myTeamId]
  );

  const primaryActionLabel =
    mode === "target"
      ? "Find trade packages"
      : mode === "offer"
      ? "Find return offers"
      : "Evaluate trade";

  return (
    <div className="flex min-h-screen flex-col bg-court text-arena">
      <a
        href="#trade-desk"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:bg-nba-blue focus:px-4 focus:py-2 focus:text-xs focus:font-semibold focus:text-white"
      >
        Skip to trade desk
      </a>
      {/* NBA Broadcast Header Bar with Iconic League Tricolor Strip */}
      <header className="sticky top-0 z-30 bg-arena text-white">
        <div className="flex h-1 w-full">
          <div className="w-1/2 bg-nba-blue" />
          <div className="w-1/2 bg-nba-red" />
        </div>
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-4 py-3 sm:px-6">
          <div className="flex items-baseline gap-3">
            <span className="font-display text-2xl font-bold tracking-wide text-white">
              bballtrade
            </span>
            <span className="hidden text-xs text-white/75 sm:inline">
              NBA Front Office Trade Desk
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <label className="flex items-center gap-2 border border-white/20 bg-white/10 px-3 py-1.5 text-xs text-white">
              <span className="font-medium text-white/75">Your team</span>
              {myTeam && (
                <span
                  className="inline-block h-2.5 w-2.5 ring-1 ring-white/40"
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
                className="bg-transparent font-bold text-white focus:outline-none"
              >
                {teams.map((t) => (
                  <option
                    key={t.id}
                    value={t.id}
                    className="bg-arena text-white"
                  >
                    {t.abbreviation} ({t.name})
                  </option>
                ))}
              </select>
            </label>

            <button
              type="button"
              onClick={() => setGateOpen(true)}
              className={`inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-semibold transition-[background-color,transform] duration-150 active:translate-y-px ${
                verified
                  ? "bg-nba-green text-white"
                  : "bg-nba-red text-white hover:bg-nba-blue"
              }`}
            >
              {verified ? (
                <>
                  <ShieldCheck className="h-3.5 w-3.5" />
                  {isVIP ? "VIP pass active" : "Verified"}
                </>
              ) : (
                <>
                  <ShieldAlert className="h-3.5 w-3.5" />
                  Verify access
                </>
              )}
            </button>
          </div>
        </div>
      </header>

      <main
        id="trade-desk"
        className="mx-auto w-full max-w-6xl flex-1 space-y-6 px-4 py-6 sm:px-6"
      >
        {/* NBA Half-Court Blueprint Hero Banner */}
        <CourtBanner myTeam={myTeam} teamCount={teams.length || 30} />

        {/* Horizontal Mode Navigation */}
        <nav
          aria-label="Trade desk modes"
          className="flex border-b border-slate-200"
        >
          {(
            [
              { id: "evaluate", label: "Trade machine" },
              { id: "target", label: "Target a player" },
              { id: "offer", label: "Shop my player" },
            ] as { id: TradeMode; label: string }[]
          ).map((tab) => {
            const active = mode === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => {
                  if (submitting) cancelRequest();
                  setMode(tab.id);
                  setError(null);
                  setDiscoveryResult(null);
                  setEvalResult(null);
                  if (
                    tab.id !== "offer" &&
                    partnerTeamId === 0 &&
                    otherTeams[0]
                  ) {
                    setPartnerTeamId(otherTeams[0].id);
                  }
                }}
                className={`border-b-2 px-4 py-2.5 text-sm font-semibold transition-colors ${
                  active
                    ? "border-nba-red text-nba-blue"
                    : "border-transparent text-slate-500 hover:text-arena"
                }`}
              >
                {tab.label}
              </button>
            );
          })}
        </nav>

        {/* Active Team Payroll Strip (Modes 1a & 1b) */}
        {myTeam && mode !== "evaluate" && (
          <SalaryCapBar
            teamAbbr={myTeam.abbreviation}
            teamColor={myTeam.primary_color}
            currentPayroll={myTeam.total_payroll_usd}
            thresholds={thresholds}
            warnings={myTeam.cap_warnings}
          />
        )}

        {/* MODE 1A: TARGET A PLAYER */}
        {mode === "target" && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 border border-slate-200 bg-white px-4 py-3">
              <p className="text-sm text-slate-700">
                Choose the franchise holding the player you want to acquire.
              </p>
              <select
                value={partnerTeamId}
                onChange={(e) => setPartnerTeamId(Number(e.target.value))}
                aria-label="Target team"
                className="border border-slate-300 bg-court px-3 py-2 text-sm font-semibold text-arena focus:border-nba-blue focus:outline-none"
              >
                {otherTeams.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.abbreviation} ({t.name},{" "}
                    {formatMoney(t.total_payroll_usd)})
                  </option>
                ))}
              </select>
            </div>

            <RosterPicker
              title={
                partnerTeam
                  ? `${partnerTeam.name} roster`
                  : "Target team roster"
              }
              subtitle="Pick the player you want. We will build three return packages from your roster."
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

        {/* MODE 1B: SHOP MY PLAYER */}
        {mode === "offer" && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 border border-slate-200 bg-white px-4 py-3">
              <p className="text-sm text-slate-700">
                Search across the entire league for best-fit partners or lock in
                one team.
              </p>
              <select
                value={partnerTeamId}
                onChange={(e) => setPartnerTeamId(Number(e.target.value))}
                aria-label="Partner team preference"
                className="border border-slate-300 bg-court px-3 py-2 text-sm font-semibold text-arena focus:border-nba-blue focus:outline-none"
              >
                <option value={0}>Best-fit teams across the NBA</option>
                {otherTeams.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.abbreviation} ({t.name})
                  </option>
                ))}
              </select>
            </div>

            <RosterPicker
              title={myTeam ? `${myTeam.name} roster` : "Your roster"}
              subtitle="Pick the player you want to shop for trade returns."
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

        {/* MODE 2: 2-TEAM & UNLIMITED MULTI-TEAM TRADE MACHINE */}
        {mode === "evaluate" && isMultiTeamMode && (
          <MultiTeamTradePanel
            allTeams={teams}
            slots={multiSlots}
            thresholds={thresholds}
            copiedLink={copiedLink}
            onChangeSlots={setMultiSlots}
            onAddTeam={addTeamToTrade}
            onRemoveTeam={removeTeamFromTrade}
            onCopyLink={copyShareLink}
          />
        )}

        {mode === "evaluate" && !isMultiTeamMode && (
          <div className="space-y-4">
            {/* Mode 2 Toolbar: Share Trade + Expand to Multi-Team (3 to 30 Teams) */}
            <div className="flex flex-wrap items-center justify-between gap-3 border border-slate-200 bg-white px-4 py-2.5 text-xs">
              <span className="font-semibold text-slate-600">
                2-team trade desk — add teams for 3 to 30 team blockbusters
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={copyShareLink}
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
                <button
                  type="button"
                  onClick={addTeamToTrade}
                  className="inline-flex items-center gap-1.5 bg-nba-blue px-3 py-1.5 text-xs font-semibold text-white transition-colors hover:bg-arena"
                >
                  <Plus className="h-3.5 w-3.5" />
                  Add 3rd team
                </button>
              </div>
            </div>

            {/* Live Visual Trade Matchup Strip */}
            {myTeam && partnerTeam && (teamASelectedIds.length > 0 || teamBSelectedIds.length > 0) && (
              <div className="flex flex-wrap items-center justify-between gap-4 border border-slate-200 bg-white px-4 py-3">
                <div className="flex items-center gap-3">
                  <TeamCrest
                    abbr={myTeam.abbreviation}
                    primaryColor={myTeam.primary_color}
                    secondaryColor={myTeam.secondary_color}
                    size="sm"
                  />
                  <div>
                    <div className="text-xs font-semibold text-slate-500">
                      {myTeam.abbreviation} sends ({teamASelectedIds.length})
                    </div>
                    <div className="font-display text-lg font-bold leading-tight tabular-nums text-arena">
                      {formatMoney(teamAOutSalary)}
                    </div>
                  </div>
                </div>

                <div className="flex items-center gap-2 text-xs font-semibold text-nba-blue">
                  <ArrowLeftRight className="h-4 w-4" />
                  <span className="tabular-nums">
                    Delta {formatMoney(Math.abs(teamAOutSalary - teamBOutSalary))}
                  </span>
                </div>

                <div className="flex items-center gap-3">
                  <div className="text-right">
                    <div className="text-xs font-semibold text-slate-500">
                      {partnerTeam.abbreviation} sends ({teamBSelectedIds.length})
                    </div>
                    <div className="font-display text-lg font-bold leading-tight tabular-nums text-arena">
                      {formatMoney(teamBOutSalary)}
                    </div>
                  </div>
                  <TeamCrest
                    abbr={partnerTeam.abbreviation}
                    primaryColor={partnerTeam.primary_color}
                    secondaryColor={partnerTeam.secondary_color}
                    size="sm"
                  />
                </div>
              </div>
            )}

            <div className="grid gap-5 lg:grid-cols-2">
            {/* Team A Column */}
            <div className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2 border border-slate-200 bg-white px-4 py-2.5 text-xs">
                <span className="font-display text-base font-bold text-arena">
                  {myTeam?.name}
                </span>
                <label className="flex items-center gap-1.5 text-slate-600">
                  <span>Goal</span>
                  <select
                    value={teamAGoal}
                    onChange={(e) => setTeamAGoal(e.target.value)}
                    aria-label="Team A trade goal"
                    className="border border-slate-300 bg-court px-2 py-1 text-xs font-semibold text-arena focus:border-nba-blue focus:outline-none"
                  >
                    <option value="">Auto ({myTeam?.team_direction || "team default"})</option>
                    <option value="win_now">Win now</option>
                    <option value="rebuild_picks">Rebuild & collect picks</option>
                    <option value="clear_cap">Clear cap space</option>
                  </select>
                </label>
              </div>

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
                title={`${myTeam?.abbreviation || "Team A"} outgoing`}
                subtitle={`Outgoing salary: ${formatMoney(teamAOutSalary)}`}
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

              <div className="flex items-center justify-between border border-slate-200 bg-white px-4 py-2.5 text-xs">
                <span className="font-semibold text-slate-700">
                  {myTeam?.abbreviation} draft picks included
                </span>
                <div className="flex items-center gap-4">
                  <label className="flex items-center gap-1.5 text-slate-600">
                    1st round
                    <input
                      type="number"
                      min={0}
                      max={5}
                      value={teamAFirsts}
                      onChange={(e) => setTeamAFirsts(Number(e.target.value))}
                      className="w-12 border border-slate-300 bg-court px-2 py-1 text-center tabular-nums font-semibold text-arena"
                    />
                  </label>
                  <label className="flex items-center gap-1.5 text-slate-600">
                    2nd round
                    <input
                      type="number"
                      min={0}
                      max={6}
                      value={teamASeconds}
                      onChange={(e) => setTeamASeconds(Number(e.target.value))}
                      className="w-12 border border-slate-300 bg-court px-2 py-1 text-center tabular-nums font-semibold text-arena"
                    />
                  </label>
                </div>
              </div>
            </div>

            {/* Team B Column */}
            <div className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2 border border-slate-200 bg-white px-4 py-2.5 text-xs">
                <select
                  value={partnerTeamId}
                  onChange={(e) => setPartnerTeamId(Number(e.target.value))}
                  aria-label="Trade partner team"
                  className="bg-transparent font-display text-base font-bold text-arena focus:outline-none"
                >
                  {otherTeams.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.abbreviation} ({t.name})
                    </option>
                  ))}
                </select>
                <label className="flex items-center gap-1.5 text-slate-600">
                  <span>Goal</span>
                  <select
                    value={teamBGoal}
                    onChange={(e) => setTeamBGoal(e.target.value)}
                    aria-label="Trade partner goal"
                    className="border border-slate-300 bg-court px-2 py-1 text-xs font-semibold text-arena focus:border-nba-blue focus:outline-none"
                  >
                    <option value="">
                      Auto ({partnerTeam?.team_direction || "team default"})
                    </option>
                    <option value="win_now">Win now</option>
                    <option value="rebuild_picks">Rebuild & collect picks</option>
                    <option value="clear_cap">Clear cap space</option>
                  </select>
                </label>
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
                title={`${partnerTeam?.abbreviation || "Team B"} outgoing`}
                subtitle={`Outgoing salary: ${formatMoney(teamBOutSalary)}`}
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

              <div className="flex items-center justify-between border border-slate-200 bg-white px-4 py-2.5 text-xs">
                <span className="font-semibold text-slate-700">
                  {partnerTeam?.abbreviation} draft picks included
                </span>
                <div className="flex items-center gap-4">
                  <label className="flex items-center gap-1.5 text-slate-600">
                    1st round
                    <input
                      type="number"
                      min={0}
                      max={5}
                      value={teamBFirsts}
                      onChange={(e) => setTeamBFirsts(Number(e.target.value))}
                      className="w-12 border border-slate-300 bg-court px-2 py-1 text-center tabular-nums font-semibold text-arena"
                    />
                  </label>
                  <label className="flex items-center gap-1.5 text-slate-600">
                    2nd round
                    <input
                      type="number"
                      min={0}
                      max={6}
                      value={teamBSeconds}
                      onChange={(e) => setTeamBSeconds(Number(e.target.value))}
                      className="w-12 border border-slate-300 bg-court px-2 py-1 text-center tabular-nums font-semibold text-arena"
                    />
                  </label>
                </div>
              </div>
            </div>
          </div>
          </div>
        )}

        {/* Action & Live Progress Bar */}
        <div className="space-y-3 border-t border-slate-200 pt-5">
          <div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="text-xs text-slate-600">
              {error ? (
                <span className="font-semibold text-nba-red">{error}</span>
              ) : (
                <span>
                  Salary matching checks 125% + $250K and Second Apron rules
                  automatically before AI valuation.
                </span>
              )}
            </div>

            <div className="flex w-full shrink-0 items-center gap-2 sm:w-auto">
              {submitting && (
                <button
                  type="button"
                  onClick={cancelRequest}
                  className="inline-flex items-center justify-center gap-1.5 border border-nba-red bg-white px-4 py-3 text-sm font-semibold text-nba-red transition-[background-color,transform] duration-150 hover:bg-nba-red hover:text-white active:translate-y-px"
                >
                  <X className="h-4 w-4" />
                  Cancel
                </button>
              )}

              <button
                type="button"
                onClick={runAction}
                disabled={submitting}
                className="inline-flex flex-1 items-center justify-center gap-2 bg-nba-blue px-6 py-3 text-sm font-bold text-white transition-[background-color,transform] duration-150 hover:bg-nba-red active:translate-y-px disabled:opacity-60 sm:flex-none"
              >
                {submitting ? (
                  <>
                    <Loader2 className="h-4 w-4 animate-spin" />
                    Evaluating ({elapsedSec}s)...
                  </>
                ) : (
                  primaryActionLabel
                )}
              </button>
            </div>
          </div>

          {/* Live Status Notice When AI Takes Longer Than Expected */}
          {submitting && (
            <div className="flex flex-wrap items-center justify-between gap-2 border border-nba-blue/25 bg-nba-blue/[0.04] px-4 py-2.5 text-xs text-arena">
              <div className="flex items-center gap-2">
                <Clock className="h-4 w-4 shrink-0 text-nba-blue" />
                <span>
                  {elapsedSec < 8
                    ? "Analyzing contracts, salary cap rules, and historical NBA trade benchmarks..."
                    : elapsedSec < 20
                    ? "Taking longer than usual — Gemini is weighing contract years, player age, and draft-pick balance."
                    : "High demand on Gemini servers — waiting on automatic failover model. You can keep waiting or click Cancel to retry."}
                </span>
              </div>
              <span className="tabular-nums font-semibold text-nba-blue">
                {elapsedSec}s elapsed
              </span>
            </div>
          )}
        </div>

        {/* Output Panels */}
        {discoveryResult && <DiscoveryResults data={discoveryResult} />}
        {evalResult && <EvaluationResults data={evalResult} />}
      </main>

      <footer className="mt-12 border-t border-slate-200 bg-white">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-2 px-4 py-4 text-xs text-slate-500 sm:px-6">
          <span className="font-semibold text-arena">bballtrade</span>
          <span>
            2026–27 NBA rosters and simplified 125% + $250K salary matching
          </span>
        </div>
      </footer>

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
