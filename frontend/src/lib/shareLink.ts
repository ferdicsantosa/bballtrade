export interface ShareableTeamEntry {
  abbr: string;
  goal: string;
  firsts: number;
  seconds: number;
  // For 2-team trades destAbbr is omitted; for 3+ teams it holds destination team abbreviation.
  players: { id: string; toAbbr?: string }[];
  picksToAbbr?: string;
}

const GOAL_TO_CODE: Record<string, string> = {
  "": "a",
  win_now: "w",
  rebuild_picks: "r",
  clear_cap: "c",
};

const CODE_TO_GOAL: Record<string, string> = {
  a: "",
  w: "win_now",
  r: "rebuild_picks",
  c: "clear_cap",
};

function compactPlayerId(id: string): string {
  return id.startsWith("espn-") ? `e${id.slice(5)}` : id;
}

function expandPlayerId(raw: string): string {
  if (/^e\d+$/.test(raw)) {
    return `espn-${raw.slice(1)}`;
  }
  return raw;
}

/**
 * Encodes a 2-to-30 team Mode 2 trade into a compact, stateless `?t=` query value
 * (~70–120 chars for typical trades, $0 cost, zero database writes).
 * Format per team: ABBR:p1[~DEST],p2[~DEST]:firsts-seconds[~PICKDEST]:goalCode
 */
export function encodeShareableTrade(entries: ShareableTeamEntry[]): string {
  const isMulti = entries.length > 2;
  return entries
    .map((e) => {
      const playersPart = e.players
        .map((p) => {
          const cid = compactPlayerId(p.id);
          return isMulti && p.toAbbr ? `${cid}~${p.toAbbr}` : cid;
        })
        .join(",");
      const picksBase = `${e.firsts || 0}-${e.seconds || 0}`;
      const picksPart =
        isMulti && e.picksToAbbr && (e.firsts > 0 || e.seconds > 0)
          ? `${picksBase}~${e.picksToAbbr}`
          : picksBase;
      const goalCode = GOAL_TO_CODE[e.goal] || "a";
      return `${e.abbr}:${playersPart}:${picksPart}:${goalCode}`;
    })
    .join("|");
}

export function decodeShareableTrade(raw: string): ShareableTeamEntry[] | null {
  if (!raw || !raw.includes("|")) return null;
  const chunks = raw.split("|").filter(Boolean);
  if (chunks.length < 2 || chunks.length > 30) return null;

  const entries: ShareableTeamEntry[] = [];
  for (const chunk of chunks) {
    const [abbrRaw, playersRaw = "", picksRaw = "0-0", goalCode = "a"] =
      chunk.split(":");
    const abbr = abbrRaw.trim().toUpperCase();
    if (!abbr) return null;

    const players = playersRaw
      .split(",")
      .filter(Boolean)
      .map((token) => {
        const [idPart, toPart] = token.split("~");
        return {
          id: expandPlayerId(idPart),
          toAbbr: toPart ? toPart.trim().toUpperCase() : undefined,
        };
      });

    const [picksCounts, picksToPart] = picksRaw.split("~");
    const [fStr = "0", sStr = "0"] = (picksCounts || "0-0").split("-");
    const firsts = Math.max(0, Math.min(5, Number(fStr) || 0));
    const seconds = Math.max(0, Math.min(6, Number(sStr) || 0));

    entries.push({
      abbr,
      goal: CODE_TO_GOAL[goalCode] ?? "",
      firsts,
      seconds,
      players,
      picksToAbbr: picksToPart ? picksToPart.trim().toUpperCase() : undefined,
    });
  }

  return entries.length >= 2 ? entries : null;
}

export function buildShareUrl(entries: ShareableTeamEntry[]): string {
  const encoded = encodeShareableTrade(entries);
  const url = new URL(window.location.href);
  url.search = "";
  url.searchParams.set("t", encoded);
  return url.toString();
}
