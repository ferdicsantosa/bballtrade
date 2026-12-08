"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";
import { Lock, RefreshCw, ShieldCheck, X } from "lucide-react";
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
        err instanceof Error
          ? err.message
          : "Could not load security code. Refresh to try again."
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
        theme: "light",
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
      setError("Complete the Cloudflare Turnstile check before continuing.");
      return;
    }
    if (!captchaAnswer.trim()) {
      setError("Enter the 5-character security code shown above.");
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
      setError(
        err instanceof Error
          ? err.message
          : "Verification failed. Enter the new code and try again."
      );
      loadCaptcha();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-arena/65 p-4">
      <div className="relative w-full max-w-md border border-slate-200 bg-white p-6 shadow-[0_20px_50px_-15px_rgba(11,21,40,0.4)]">
        <button
          type="button"
          onClick={onClose}
          className="absolute right-4 top-4 p-1.5 text-slate-400 hover:bg-muted hover:text-arena"
          aria-label="Close verification dialog"
        >
          <X className="h-5 w-5" />
        </button>

        <div className="mb-5 flex items-start gap-3">
          <ShieldCheck className="mt-0.5 h-6 w-6 shrink-0 text-nba-blue" />
          <div>
            <h2 className="font-display text-2xl font-bold leading-none text-arena">
              Verify human access
            </h2>
            <p className="mt-1.5 text-xs leading-relaxed text-slate-600">
              Complete both checks to unlock 10 daily trade evaluations. Your
              session stays verified for 30 minutes.
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          {/* Hidden Honeypot */}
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

          <div className="border border-slate-200 bg-court p-3">
            <div className="mb-2 flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Cloudflare Turnstile</span>
              {turnstileToken && (
                <span className="font-semibold text-nba-green">Passed</span>
              )}
            </div>
            <div ref={turnstileRef} className="min-h-[65px]" />
          </div>

          <div className="border border-slate-200 bg-court p-3">
            <div className="mb-2 flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Security code</span>
              <button
                type="button"
                onClick={loadCaptcha}
                disabled={loadingCaptcha}
                className="inline-flex items-center gap-1 font-semibold text-nba-blue hover:underline"
              >
                <RefreshCw
                  className={`h-3.5 w-3.5 ${
                    loadingCaptcha ? "animate-spin" : ""
                  }`}
                />
                New code
              </button>
            </div>

            <div className="mb-3 flex items-center justify-center bg-arena p-2">
              {challenge?.image_data ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={challenge.image_data}
                  alt="CAPTCHA security code"
                  className="h-16 w-[200px] select-none"
                />
              ) : (
                <div className="flex h-16 items-center text-xs text-white/70">
                  Loading security code...
                </div>
              )}
            </div>

            <input
              type="text"
              value={captchaAnswer}
              onChange={(e) => setCaptchaAnswer(e.target.value.toUpperCase())}
              placeholder="Enter the 5-character code"
              maxLength={8}
              autoComplete="off"
              className="w-full border border-slate-300 bg-white px-3 py-2 text-center text-base font-bold tracking-[0.25em] text-arena placeholder:text-sm placeholder:font-normal placeholder:tracking-normal placeholder:text-slate-400 focus:border-nba-blue focus:outline-none"
            />
          </div>

          {/* Optional Owner / VIP Pass */}
          <div>
            <button
              type="button"
              onClick={() => setShowVipInput((v) => !v)}
              className="text-xs font-medium text-slate-500 underline decoration-slate-300 underline-offset-2 hover:text-arena"
            >
              {showVipInput
                ? "Hide owner pass"
                : "Have an owner or demo pass?"}
            </button>
            {showVipInput && (
              <input
                type="password"
                value={vipPasscode}
                onChange={(e) => setVipPasscode(e.target.value)}
                placeholder="Enter passcode to remove the 10/day limit"
                autoComplete="off"
                className="mt-2 w-full border border-slate-300 bg-white px-3 py-2 text-xs text-arena placeholder:text-slate-400 focus:border-nba-blue focus:outline-none"
              />
            )}
          </div>

          {error && (
            <div className="border border-nba-red/30 bg-nba-red/5 px-3 py-2 text-xs text-nba-red">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={submitting || loadingCaptcha}
            className="flex w-full items-center justify-center gap-2 bg-nba-blue px-4 py-3 text-sm font-semibold text-white transition-[background-color,transform] duration-150 hover:bg-nba-red active:translate-y-px disabled:opacity-50"
          >
            <Lock className="h-4 w-4" />
            {submitting ? "Verifying..." : "Verify human access"}
          </button>
        </form>
      </div>
    </div>
  );
}
