"use client";

import React from "react";
import { formatMoney } from "@/lib/api";
import type { TeamWithPayroll } from "@/lib/types";

interface TeamCrestProps {
  abbr: string;
  primaryColor: string;
  secondaryColor?: string;
  size?: "sm" | "md" | "lg";
}

/** Crisp NBA franchise shield crest using the team's official primary & secondary hex colors. */
export function TeamCrest({
  abbr,
  primaryColor,
  secondaryColor = "#FFFFFF",
  size = "md",
}: TeamCrestProps) {
  const dims =
    size === "lg"
      ? "h-14 w-14 text-xl"
      : size === "sm"
      ? "h-8 w-8 text-xs"
      : "h-10 w-10 text-sm";

  return (
    <div
      className={`relative flex shrink-0 items-center justify-center font-display font-bold tracking-wider text-white select-none ${dims}`}
      style={{ backgroundColor: primaryColor }}
      aria-hidden="true"
    >
      {/* Subtle basketball seam accent in team's secondary color */}
      <svg
        viewBox="0 0 48 48"
        className="pointer-events-none absolute inset-0 h-full w-full opacity-25"
        fill="none"
      >
        <circle
          cx="24"
          cy="24"
          r="20"
          stroke={secondaryColor}
          strokeWidth="1.5"
        />
        <path
          d="M11 10 C18 18, 18 30, 11 38"
          stroke={secondaryColor}
          strokeWidth="1.2"
        />
        <path
          d="M37 10 C30 18, 30 30, 37 38"
          stroke={secondaryColor}
          strokeWidth="1.2"
        />
      </svg>
      <span className="relative z-10">{abbr}</span>
    </div>
  );
}

interface CourtBannerProps {
  myTeam?: TeamWithPayroll;
  teamCount: number;
}

/** Broadcast-grade NBA Half-Court Blueprint Banner for the active franchise. */
export function CourtBanner({ myTeam, teamCount }: CourtBannerProps) {
  return (
    <section className="relative overflow-hidden bg-arena text-white">
      {/* Architectural NBA Half-Court Line Art (Right Side) */}
      <svg
        viewBox="0 0 420 220"
        fill="none"
        aria-hidden="true"
        className="pointer-events-none absolute right-0 top-0 h-full w-auto opacity-[0.16]"
      >
        {/* Outer court boundary */}
        <rect
          x="10"
          y="10"
          width="400"
          height="200"
          stroke="white"
          strokeWidth="1.5"
        />
        {/* Half-court line & center circle */}
        <line x1="10" y1="10" x2="10" y2="210" stroke="white" strokeWidth="1.5" />
        <path
          d="M10 68 A42 42 0 0 1 10 152"
          stroke="white"
          strokeWidth="1.5"
        />
        {/* 3-point arc */}
        <path
          d="M410 26 L345 26 A108 108 0 0 0 345 194 L410 194"
          stroke={myTeam?.secondary_color || "#D97706"}
          strokeWidth="2"
        />
        {/* Key / Paint */}
        <rect
          x="295"
          y="64"
          width="115"
          height="92"
          fill={myTeam?.primary_color || "#1D428A"}
          fillOpacity="0.45"
          stroke="white"
          strokeWidth="1.5"
        />
        {/* Free-throw circle */}
        <circle
          cx="295"
          cy="110"
          r="34"
          stroke="white"
          strokeWidth="1.5"
        />
        {/* Backboard & Rim */}
        <line
          x1="392"
          y1="92"
          x2="392"
          y2="128"
          stroke="white"
          strokeWidth="2.5"
        />
        <circle
          cx="382"
          cy="110"
          r="6.5"
          stroke="#C8102E"
          strokeWidth="2"
        />
      </svg>

      <div className="relative z-10 flex flex-wrap items-center justify-between gap-6 px-5 py-6 sm:px-6">
        <div className="flex items-center gap-4">
          {myTeam ? (
            <TeamCrest
              abbr={myTeam.abbreviation}
              primaryColor={myTeam.primary_color}
              secondaryColor={myTeam.secondary_color}
              size="lg"
            />
          ) : (
            <TeamCrest abbr="NBA" primaryColor="#1D428A" size="lg" />
          )}
          <div>
            <h1 className="font-display text-3xl font-bold leading-none text-white sm:text-4xl">
              {myTeam ? myTeam.name : "NBA Trade Desk"}
            </h1>
            <p className="mt-1.5 max-w-[62ch] text-sm leading-relaxed text-white/80">
              Build legal NBA trades against the salary cap, luxury tax, and
              first apron, then price draft-pick compensation against real
              league deals.
            </p>
          </div>
        </div>

        {/* Live Franchise Snapshot */}
        {myTeam && (
          <div className="flex flex-wrap items-center gap-5 border-t border-white/15 pt-3 text-xs sm:border-t-0 sm:pt-0">
            <div>
              <div className="text-white/70">Active payroll</div>
              <div className="mt-0.5 font-display text-2xl font-bold leading-none tabular-nums text-white">
                {formatMoney(myTeam.total_payroll_usd)}
              </div>
            </div>
            <div className="h-8 w-px bg-white/15" />
            <div>
              <div className="text-white/70">Roster</div>
              <div className="mt-0.5 font-display text-2xl font-bold leading-none tabular-nums text-white">
                {myTeam.player_count} players
              </div>
            </div>
            <div className="h-8 w-px bg-white/15" />
            <div>
              <div className="text-white/70">League database</div>
              <div className="mt-0.5 font-display text-2xl font-bold leading-none tabular-nums text-white">
                {teamCount} teams
              </div>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
