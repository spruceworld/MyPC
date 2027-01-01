"use client";

import { createContext, use, useEffect, useRef, useState, type ReactNode } from "react";
import { X } from "lucide-react";
import type { Command, Presence } from "@/lib/types";
import { presenceLabel } from "@/lib/presence";
import { roundTripMs, statusText } from "@/lib/commands";

/** Shared clock (ms), ticked by the dashboard so renders stay pure. */
export const NowContext = createContext(0);

/**
 * Status marker: a solid lime triangle when the PC is online, an outline
 * otherwise. Deliberately static.
 */
export function StatusMark({ presence, className = "" }: { presence: Presence; className?: string }) {
  const online = presence === "online";
  const stroke = presence === "shutting_down" || presence === "restarting" ? "var(--warn)" : "var(--muted)";
  return (
    <svg
      viewBox="0 0 10 10"
      className={`size-2.5 shrink-0 ${className}`}
      role="img"
      aria-label={presenceLabel[presence]}
    >
      <path
        d="M5 1 9.33 9H.67z"
        fill={online ? "var(--lime)" : "none"}
        stroke={online ? "var(--lime)" : stroke}
        strokeWidth={online ? 0 : 1.2}
        strokeLinejoin="round"
      />
    </svg>
  );
}

export function Section({ title, children, right }: { title: string; children: ReactNode; right?: ReactNode }) {
  return (
    <section className="border-t border-line pt-5">
      <div className="mb-3 flex items-center justify-between">
        <h3 className="text-sm font-medium text-muted">{title}</h3>
        {right}
      </div>
      {children}
    </section>
  );
}

type ActionProps = {
  icon: ReactNode;
  label: string;
  onRun: () => Promise<Command | void>;
  command?: Command;
  confirm?: string;
  tone?: "default" | "danger";
  disabled?: boolean;
  size?: "md" | "lg";
};

/**
 * A control tile. Shows the live status of the last command it sent and how
 * long the round trip took. With `confirm`, the first tap arms it and a
 * second tap within 3 s fires.
 */
const NO_REPLY_MS = 5000;

export function Action({ icon, label, onRun, command, confirm, tone = "default", disabled, size = "md" }: ActionProps) {
  const [armed, setArmed] = useState(false);
  const [sending, setSending] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const now = use(NowContext);

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  async function click() {
    setErr(null);
    navigator.vibrate?.(8);
    if (confirm && !armed) {
      setArmed(true);
      timer.current = setTimeout(() => setArmed(false), 3000);
      return;
    }
    if (timer.current) clearTimeout(timer.current);
    setArmed(false);
    setSending(true);
    try {
      await onRun();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed");
    } finally {
      setSending(false);
    }
  }

  // A press the PC hasn't answered in a few seconds isn't "sending" any more:
  // say so and let the tile be pressed again.
  const waiting = command?.status === "pending" || command?.status === "delivered";
  const age = command ? now - new Date(command.created_at).getTime() : 0;
  const stuck = waiting && age > NO_REPLY_MS;
  const busy = sending || (waiting && !stuck);
  const recent = command?.completed_at && now - new Date(command.completed_at).getTime() < 8000;
  const ok = recent && command?.status === "succeeded";
  const bad = err || (recent && (command?.status === "failed" || command?.status === "expired"));
  const ms = ok && command ? roundTripMs(command) : null;

  let note: ReactNode = null;
  if (busy) note = <span className="text-muted">sending</span>;
  else if (stuck) note = <span className="text-warn">no reply</span>;
  else if (ok) note = <span className="text-accent">{ms != null ? `${ms} ms` : "done"}</span>;
  else if (bad) note = <span className="text-danger">failed</span>;

  return (
    <button
      onClick={click}
      disabled={disabled || sending}
      title={
        bad
          ? (err ?? command?.error ?? statusText[command!.status])
          : stuck
            ? "The PC hasn't answered. It may be offline, asleep or starting up."
            : undefined
      }
      className={[
        "flex flex-col items-start justify-between gap-3 rounded-lg border p-3 text-left transition-colors active:bg-panel-2 disabled:opacity-40",
        size === "lg" ? "min-h-[104px]" : "min-h-[80px]",
        armed
          ? "border-danger bg-danger/10 text-danger"
          : tone === "danger"
            ? "border-line bg-panel hover:border-danger/50"
            : "border-line bg-panel hover:border-muted/50",
      ].join(" ")}
    >
      <span className="flex w-full items-center justify-between font-mono text-[11px]">
        <span className={armed ? "text-danger" : "text-text"}>{icon}</span>
        {note}
      </span>
      <span className="text-sm font-medium leading-tight">{armed ? (confirm ?? label) : label}</span>
    </button>
  );
}

export function Sheet({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
}) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-black/80 sm:items-center" onClick={onClose}>
      <div
        role="dialog"
        aria-modal
        aria-label={title}
        className="w-full max-w-md rounded-t-xl border border-line bg-bg p-6 pb-[max(1.5rem,env(safe-area-inset-bottom))] sm:rounded-xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-5 flex items-center justify-between">
          <h2 className="text-lg font-semibold">{title}</h2>
          <button onClick={onClose} className="p-1 text-muted hover:text-text" aria-label="Close">
            <X className="size-5" />
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}

export const inputClass =
  "h-11 w-full rounded-lg border border-line bg-panel px-3 text-[15px] outline-none placeholder:text-muted/70 focus:border-muted";

export const primaryButton =
  "inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-text px-4 text-[15px] font-medium text-bg transition-colors hover:bg-white disabled:opacity-50";

export const ghostButton =
  "inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-line px-4 text-[15px] font-medium transition-colors hover:bg-panel disabled:opacity-50";
