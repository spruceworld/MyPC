"use client";

import { createContext, use, useEffect, useRef, useState, type ReactNode } from "react";
import { Check, Loader2, X } from "lucide-react";
import type { Command, Presence } from "@/lib/types";
import { presenceLabel } from "@/lib/presence";
import { statusText } from "@/lib/commands";

/** Shared clock (ms), ticked by the dashboard so renders stay pure. */
export const NowContext = createContext(0);

export function PresenceDot({ presence }: { presence: Presence }) {
  const color =
    presence === "online"
      ? "bg-accent dot-online"
      : presence === "sleeping"
        ? "bg-sky-400"
        : presence === "offline"
          ? "bg-muted/50"
          : "bg-warn";
  return (
    <span className={`inline-block size-2.5 shrink-0 rounded-full ${color}`} aria-label={presenceLabel[presence]} />
  );
}

export function Section({ title, children, right }: { title: string; children: ReactNode; right?: ReactNode }) {
  return (
    <section className="rounded-2xl border border-line bg-panel p-4">
      <div className="mb-3 flex items-center justify-between">
        <h3 className="text-xs font-medium uppercase tracking-wider text-muted">{title}</h3>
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
};

/**
 * A control tile. Shows the live status of the last command it sent.
 * With `confirm`, the first tap arms it and a second tap within 3 s fires.
 */
export function Action({ icon, label, onRun, command, confirm, tone = "default", disabled }: ActionProps) {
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

  const busy = sending || command?.status === "pending" || command?.status === "delivered";
  const recent = command?.completed_at && now - new Date(command.completed_at).getTime() < 8000;
  const ok = recent && command?.status === "succeeded";
  const bad = err || (recent && (command?.status === "failed" || command?.status === "expired"));

  return (
    <button
      onClick={click}
      disabled={disabled || sending}
      title={bad ? (err ?? command?.error ?? statusText[command!.status]) : undefined}
      className={[
        "group relative flex min-h-[84px] flex-col items-start justify-between gap-2 rounded-xl border p-3 text-left transition active:scale-[0.98] disabled:opacity-40",
        armed
          ? "border-danger bg-danger/15 text-danger"
          : tone === "danger"
            ? "border-line bg-panel-2 hover:border-danger/60"
            : "border-line bg-panel-2 hover:border-muted/60",
      ].join(" ")}
    >
      <span className="flex w-full items-center justify-between">
        <span className={armed ? "text-danger" : "text-text/90"}>{icon}</span>
        {busy && <Loader2 className="size-4 animate-spin text-muted" />}
        {!busy && ok && <Check className="size-4 text-accent" />}
        {!busy && bad && <X className="size-4 text-danger" />}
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
    <div
      className="fixed inset-0 z-50 flex items-end justify-center bg-black/60 backdrop-blur-sm sm:items-center"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal
        aria-label={title}
        className="w-full max-w-md rounded-t-3xl border border-line bg-panel p-6 pb-[max(1.5rem,env(safe-area-inset-bottom))] sm:rounded-3xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-lg font-semibold">{title}</h2>
          <button
            onClick={onClose}
            className="rounded-full p-1 text-muted hover:bg-panel-2 hover:text-text"
            aria-label="Close"
          >
            <X className="size-5" />
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}

export const inputClass =
  "h-11 w-full rounded-xl border border-line bg-panel-2 px-3 text-[15px] outline-none placeholder:text-muted/70 focus:border-muted";

export const primaryButton =
  "inline-flex h-11 items-center justify-center gap-2 rounded-xl bg-text px-4 text-[15px] font-medium text-bg transition hover:bg-white disabled:opacity-50";

export const ghostButton =
  "inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-line px-4 text-[15px] font-medium transition hover:bg-panel-2 disabled:opacity-50";
