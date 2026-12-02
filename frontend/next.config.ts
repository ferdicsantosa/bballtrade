import fs from "node:fs";
import path from "node:path";
import type { NextConfig } from "next";

// Load frontend env file from standard local / VPS paths without overriding real OS env vars.
function loadFrontendEnv() {
  const candidates = [
    process.env.BBALLTRADE_FRONTEND_ENV_FILE,
    path.join(process.cwd(), "files/etc/bballtrade/.env"),
    "/etc/bballtrade/frontend.env",
  ].filter(Boolean) as string[];

  for (const filePath of candidates) {
    if (!fs.existsSync(filePath)) continue;
    const content = fs.readFileSync(filePath, "utf8");
    for (const rawLine of content.split(/\r?\n/)) {
      const line = rawLine.trim();
      if (!line || line.startsWith("#")) continue;
      const eqIdx = line.indexOf("=");
      if (eqIdx <= 0) continue;
      const key = line.slice(0, eqIdx).trim();
      const value = line.slice(eqIdx + 1).trim().replace(/^["']|["']$/g, "");
      if (key && process.env[key] === undefined) {
        process.env[key] = value;
      }
    }
    break;
  }
}

loadFrontendEnv();

const nextConfig: NextConfig = {
  output: "standalone",
  env: {
    NEXT_PUBLIC_API_URL:
      process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080",
    NEXT_PUBLIC_TURNSTILE_SITE_KEY:
      process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY ||
      "1x00000000000000000000AA",
  },
};

export default nextConfig;
