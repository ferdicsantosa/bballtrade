"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";
import { RefreshCw, ShieldCheck, X, Lock } from "lucide-react";
import { api } from "@/lib/api";
import type { CaptchaResponse } from "@/lib/types";

declare global {
  interface Window {
    turnstile?: {
      render: (
        el: HTMLElement,
        opts: {
          sitekey: string;
          theme?: "dark" | "light";
          callback: (token: string) => void;
          "error-callback"?: () => void;
          "expired-callback"?: () => void;
        }
      ) => string;
      remove?: (widgetId: string) => void;
    };
  }
}

const TEST_SITE_KEY = "1x00000000000000000000AA";

interface VerificationGateProps {
  open: boolean;
  onClose: () => void;
  onVerified: (expiresAt: string, isVIP: boolean) => void;
}

export function VerificationGate({
  open,
  onClose,
  onVerified,
}: VerificationGateProps) {
  const [challenge, setChallenge] = useState<CaptchaResponse | null>(null);
  const [captchaAnswer, setCaptchaAnswer] = useState("");
  const [honeypot, setHoneypot] = useState("");
  const [showVipInput, setShowVipInput] = useState(false);
  const [vipPasscode, setVipPasscode] = useState("");
  const [turnstileToken, setTurnstileToken] = useState("");
  const [loadingCaptcha, setLoadingCaptcha] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const turnstileRef = useRef<HTMLDivElement | null>(null);
  const widgetIdRef = useRef<string | null>(null);

  const loadCaptcha = useCallback(async () => {
    setLoadingCaptcha(true);
    setError(null);
    setCaptchaAnswer("");
    try {
      const data = await api.getCaptcha();
      setChallenge(data);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load CAPTCHA challenge"
      );
    } finally {
      setLoadingCaptcha(false);
    }
  }, []);

  useEffect(() => {
    if (open) {
      loadCaptcha();
    }
  }, [open, loadCaptcha]);

  // Mount Cloudflare Turnstile widget when modal opens and sitekey is available
  useEffect(() => {
    if (!open || !challenge) return;
    const siteKey =
      challenge.turnstile_site_key ||
      process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY ||
      TEST_SITE_KEY;

    const mountWidget = () => {
      if (!turnstileRef.current || !window.turnstile) return;
      if (widgetIdRef.current && window.turnstile.remove) {
        window.turnstile.remove(widgetIdRef.current);
      }
      widgetIdRef.current = window.turnstile.render(turnstileRef.current, {
        sitekey: siteKey,
        theme: "dark",
        callback: (token: string) => setTurnstileToken(token),
        "expired-callback": () => setTurnstileToken(""),
        "error-callback": () => {
          if (siteKey === TEST_SITE_KEY) {
            setTurnstileToken("local-dev-turnstile-pass");
          }
        },
      });
    };

    if (window.turnstile) {
      mountWidget();
    } else {
      const existing = document.getElementById("cf-turnstile-script");
      if (!existing) {
        const script = document.createElement("script");
        script.id = "cf-turnstile-script";
        script.src =
          "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
        script.async = true;
        script.defer = true;
        script.onload = mountWidget;
        script.onerror = () => {
          if (siteKey === TEST_SITE_KEY) {
            setTurnstileToken("local-dev-turnstile-pass");
          }
        };
        document.head.appendChild(script);
      } else {
        const timer = setInterval(() => {
          if (window.turnstile) {
            clearInterval(timer);
            mountWidget();
          }
        }, 200);
        return () => clearInterval(timer);
      }
    }
  }, [open, challenge]);

  if (!open) return null;

  const isLocalTestKey =
    (challenge?.turnstile_site_key || TEST_SITE_KEY) === TEST_SITE_KEY;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!challenge) return;

    const tokenToSend =
      turnstileToken || (isLocalTestKey ? "local-dev-turnstile-pass" : "");
    if (!tokenToSend) {
      setError("Please complete the Cloudflare Turnstile check first.");
      return;
    }
    if (!captchaAnswer.trim()) {
      setError("Please enter the 5-character security code shown above.");
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      const res = await api.verifyHuman({
        turnstile_token: tokenToSend,
        captcha_id: challenge.captcha_id,
        captcha_answer: captchaAnswer.trim(),
        website: honeypot,
        vip_passcode: vipPasscode.trim() || undefined,
      });
      onVerified(res.expires_at, res.vip);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Verification failed");
      loadCaptcha();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm">
      <div className="relative w-full max-w-md rounded-2xl border border-slate-700/80 bg-court-900 p-6 shadow-2xl">
        <button
          type="button"
          onClick={onClose}
          className="absolute right-4 top-4 rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
          aria-label="Close verification modal"
        >
          <X className="h-5 w-5" />
        </button>

        <div className="mb-5 flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400 ring-1 ring-amber-500/30">
            <ShieldCheck className="h-6 w-6" />
          </div>
          <div>
            <h2 className="text-lg font-bold text-white">
              Human Verification Gate
            </h2>
            <p className="text-xs text-slate-400">
              Multi-layer anti-bot check to protect AI GM quota (valid 30 min)
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          {/* Hidden Honeypot Field */}
          <div className="hidden" aria-hidden="true">
            <label htmlFor="website-field">Website</label>
            <input
              id="website-field"
              type="text"
              tabIndex={-1}
              autoComplete="off"
              value={honeypot}
              onChange={(e) => setHoneypot(e.target.value)}
            />
          </div>

          {/* Layer 1: Cloudflare Turnstile */}
          <div className="rounded-xl border border-slate-800 bg-court-950/70 p-3">
            <div className="mb-2 flex items-center justify-between text-xs font-medium text-slate-400">
              <span>Step 1 · Cloudflare Turnstile</span>
              {turnstileToken && (
                <span className="text-emerald-400">Verified ✓</span>
              )}
            </div>
            <div ref={turnstileRef} className="min-h-[65px]" />
          </div>

          {/* Layer 2: Server-Side SVG CAPTCHA */}
          <div className="rounded-xl border border-slate-800 bg-court-950/70 p-3">
            <div className="mb-2 flex items-center justify-between text-xs font-medium text-slate-400">
              <span>Step 2 · Security Code (CAPTCHA)</span>
              <button
                type="button"
                onClick={loadCaptcha}
                disabled={loadingCaptcha}
                className="inline-flex items-center gap-1 text-sky-400 hover:text-sky-300"
              >
                <RefreshCw
                  className={`h-3.5 w-3.5 ${
                    loadingCaptcha ? "animate-spin" : ""
                  }`}
                />
                New code
              </button>
            </div>

            <div className="mb-3 flex items-center justify-center rounded-lg border border-slate-800 bg-slate-950 p-2">
              {challenge?.image_data ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={challenge.image_data}
                  alt="CAPTCHA security code"
                  className="h-16 w-[200px] select-none rounded"
                />
              ) : (
                <div className="flex h-16 items-center text-xs text-slate-500">
                  Loading challenge...
                </div>
              )}
            </div>

            <input
              type="text"
              value={captchaAnswer}
              onChange={(e) => setCaptchaAnswer(e.target.value.toUpperCase())}
              placeholder="Enter 5-character code"
              maxLength={8}
              autoComplete="off"
              className="w-full rounded-lg border border-slate-700 bg-slate-900 px-3.5 py-2.5 text-center font-mono text-base font-bold tracking-[0.3em] text-white placeholder:tracking-normal placeholder:font-sans placeholder:text-sm placeholder:font-normal placeholder:text-slate-500 focus:border-sky-500 focus:outline-none focus:ring-1 focus:ring-sky-500"
            />
          </div>

          {/* Optional Owner / Demo VIP Pass (Collapsed by Default) */}
          <div className="pt-1">
            <button
              type="button"
              onClick={() => setShowVipInput((v) => !v)}
              className="text-[11px] font-medium text-slate-400 underline decoration-slate-600 underline-offset-2 hover:text-sky-400"
            >
              {showVipInput
                ? "Hide Owner / VIP Pass"
                : "Have an Owner / Demo VIP Pass?"}
            </button>
            {showVipInput && (
              <input
                type="password"
                value={vipPasscode}
                onChange={(e) => setVipPasscode(e.target.value)}
                placeholder="Enter VIP passcode (bypasses 10/day limit)"
                autoComplete="off"
                className="mt-2 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-amber-500 focus:outline-none"
              />
            )}
          </div>

          {error && (
            <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={submitting || loadingCaptcha}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-sky-500 to-indigo-600 px-4 py-3 text-sm font-semibold text-white shadow-lg shadow-sky-500/20 transition hover:from-sky-400 hover:to-indigo-500 disabled:opacity-50"
          >
            <Lock className="h-4 w-4" />
            {submitting ? "Verifying..." : "Verify & Unlock AI GM"}
          </button>
        </form>
      </div>
    </div>
  );
}
