"use client";

import { useEffect, useMemo, useState } from "react";
import {
  AppWindow,
  ArrowLeft,
  BatteryCharging,
  BatteryMedium,
  Camera,
  Globe,
  Lock,
  LogOut,
  MessageSquare,
  Moon,
  Pause,
  Power,
  RotateCcw,
  SkipBack,
  SkipForward,
  Snowflake,
  Timer,
  Trash2,
  Volume1,
  Volume2,
  VolumeX,
  ChevronLeft,
  ChevronRight,
  Clipboard,
  Presentation,
  Square,
  Monitor,
  Layers,
} from "lucide-react";
import { getSupabase } from "@/lib/supabase/client";
import { ago, presenceLabel, presenceOf, uptime } from "@/lib/presence";
import { describeCommand, roundTripMs, statusText } from "@/lib/commands";
import type { Command, CommandType, Device } from "@/lib/types";
import { Action, Section, StatusMark, ghostButton, inputClass } from "./ui";

type Props = {
  device: Device;
  commands: Command[];
  now: number;
  onBack: () => void;
  send: (deviceId: string, type: CommandType, params?: Record<string, unknown>) => Promise<Command>;
  rename: (deviceId: string, name: string) => Promise<void>;
  remove: (deviceId: string) => Promise<void>;
};

export function DeviceDetail({ device, commands, now, onBack, send, rename, remove }: Props) {
  const presence = presenceOf(device, now);
  const mine = useMemo(() => commands.filter((c) => c.device_id === device.id), [commands, device.id]);
  const info = device.info ?? {};

  const last = (type: CommandType, match?: (p: Record<string, unknown>) => boolean) =>
    mine.find((c) => c.type === type && (!match || match(c.params)));
  const run = (type: CommandType, params?: Record<string, unknown>) => () => send(device.id, type, params);

  const reachable = presence !== "offline";
  const stats = [
    info.battery ? `${info.battery.percent}%${info.battery.charging ? " charging" : ""}` : null,
    uptime(info.uptime_sec) ? `up ${uptime(info.uptime_sec)}` : null,
    info.memory ? `RAM ${info.memory.used_pct}%` : null,
  ].filter(Boolean);

  return (
    <div className="space-y-4">
      <div className="flex items-start gap-3">
        <button onClick={onBack} className="mt-1 p-1.5 text-muted hover:text-text md:hidden" aria-label="Back">
          <ArrowLeft className="size-5" />
        </button>
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-2xl font-semibold tracking-tight">{device.name}</h2>
          <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted">
            <StatusMark presence={presence} />
            <span className="text-text/90">{presenceLabel[presence]}</span>
            {presence === "offline" && <span>· seen {ago(device.last_seen_at, now)}</span>}
            {stats.map((s) => (
              <span key={s}>· {s}</span>
            ))}
          </p>
        </div>
        {info.battery && (
          <span className="mt-1 text-muted">
            {info.battery.charging ? <BatteryCharging className="size-5" /> : <BatteryMedium className="size-5" />}
          </span>
        )}
      </div>

      {info.last_crash && (
        <p className="text-xs text-muted" title={info.last_crash}>
          MyPC recovered automatically from a problem on this PC.
        </p>
      )}

      {reachable && info.signed_in === false && (
        <p className="rounded-lg border border-line px-4 py-3 text-sm text-muted">
          <span className="font-medium text-text">At the Windows sign-in screen.</span> Shut down, restart and sleep
          work now. Keys, volume, screenshots and apps work once someone signs in.
        </p>
      )}

      {!reachable && (
        <p className="rounded-lg border border-warn/40 px-4 py-3 text-sm text-muted">
          <span className="font-medium text-warn">This PC isn&apos;t connected.</span> Power commands wait up to 15
          minutes for it. Presses such as keys, media and volume are dropped after a minute so they never fire late.
        </p>
      )}

      <Section title="Power">
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Action icon={<Lock className="size-5" />} label="Lock" onRun={run("lock")} command={last("lock")} />
          <Action
            icon={<Moon className="size-5" />}
            label="Sleep"
            onRun={run("sleep")}
            command={last("sleep")}
            confirm="Tap to sleep"
          />
          <Action
            icon={<RotateCcw className="size-5" />}
            label="Restart"
            onRun={run("restart", { delay: 0 })}
            command={last("restart")}
            confirm="Tap to restart"
            tone="danger"
          />
          <Action
            icon={<Power className="size-5" />}
            label="Shut down"
            onRun={run("shutdown", { delay: 0 })}
            command={last("shutdown", (p) => !p.delay)}
            confirm="Tap to shut down"
            tone="danger"
          />
        </div>
        <details className="group mt-2">
          <summary className="cursor-pointer list-none py-1 text-sm text-muted hover:text-text">
            More power options
          </summary>
          <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-4">
            <Action
              icon={<Timer className="size-5" />}
              label="Shut down in 10 min"
              onRun={run("shutdown", { delay: 600 })}
              command={last("shutdown", (p) => Number(p.delay) > 0)}
              confirm="Tap to schedule"
            />
            <Action
              icon={<Timer className="size-5" />}
              label="Cancel shutdown"
              onRun={run("cancel_shutdown")}
              command={last("cancel_shutdown")}
            />
            <Action
              icon={<Snowflake className="size-5" />}
              label="Hibernate"
              onRun={run("hibernate")}
              command={last("hibernate")}
              confirm="Tap to hibernate"
            />
            <Action
              icon={<LogOut className="size-5" />}
              label="Sign out"
              onRun={run("sign_out")}
              command={last("sign_out")}
              confirm="Tap to sign out"
              tone="danger"
            />
          </div>
        </details>
      </Section>

      <Section title="Media">
        <div className="grid grid-cols-3 gap-2">
          <Action
            icon={<SkipBack className="size-5" />}
            label="Previous"
            onRun={run("media", { key: "prev" })}
            command={last("media", (p) => p.key === "prev")}
          />
          <Action
            icon={<Pause className="size-5" />}
            label="Play / pause"
            onRun={run("media", { key: "play_pause" })}
            command={last("media", (p) => p.key === "play_pause")}
          />
          <Action
            icon={<SkipForward className="size-5" />}
            label="Next"
            onRun={run("media", { key: "next" })}
            command={last("media", (p) => p.key === "next")}
          />
          <Action
            icon={<Volume1 className="size-5" />}
            label="Volume −"
            onRun={run("volume", { action: "down" })}
            command={last("volume", (p) => p.action === "down")}
          />
          <Action
            icon={<VolumeX className="size-5" />}
            label="Mute"
            onRun={run("volume", { action: "mute" })}
            command={last("volume", (p) => p.action === "mute")}
          />
          <Action
            icon={<Volume2 className="size-5" />}
            label="Volume +"
            onRun={run("volume", { action: "up" })}
            command={last("volume", (p) => p.action === "up")}
          />
        </div>
        <VolumeSlider onSet={(level) => send(device.id, "volume", { action: "set", level })} />
      </Section>

      <Section title="Presentation">
        <div className="grid grid-cols-2 gap-2">
          <Action
            size="lg"
            icon={<ChevronLeft className="size-6" />}
            label="Previous"
            onRun={run("keys", { key: "left" })}
            command={last("keys", (p) => p.key === "left")}
          />
          <Action
            size="lg"
            icon={<ChevronRight className="size-6" />}
            label="Next"
            onRun={run("keys", { key: "right" })}
            command={last("keys", (p) => p.key === "right")}
          />
        </div>
        <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Action
            icon={<Presentation className="size-5" />}
            label="Start (F5)"
            onRun={run("keys", { key: "f5" })}
            command={last("keys", (p) => p.key === "f5")}
          />
          <Action
            icon={<Square className="size-5" />}
            label="Esc"
            onRun={run("keys", { key: "escape" })}
            command={last("keys", (p) => p.key === "escape")}
          />
          <Action
            icon={<Monitor className="size-5" />}
            label="Show desktop"
            onRun={run("keys", { key: "show_desktop" })}
            command={last("keys", (p) => p.key === "show_desktop")}
          />
          <Action
            icon={<Layers className="size-5" />}
            label="Switch window"
            onRun={run("keys", { key: "alt_tab" })}
            command={last("keys", (p) => p.key === "alt_tab")}
          />
        </div>
      </Section>

      <Section title="Apps & links">
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {(info.apps ?? []).map((a) => (
            <Action
              key={a.id}
              icon={<AppWindow className="size-5" />}
              label={a.name}
              onRun={run("open_app", { id: a.id, name: a.name })}
              command={last("open_app", (p) => p.id === a.id)}
            />
          ))}
        </div>
        {!info.apps?.length && <p className="text-sm text-muted">The PC reports its app list once it connects.</p>}
        <InlineSend
          icon={<Globe className="size-4" />}
          placeholder="https://… open on the PC"
          button="Open"
          validate={(v) => (/^https?:\/\/\S+$/i.test(v) ? null : "Start with http:// or https://")}
          onSend={(url) => send(device.id, "open_url", { url })}
        />
      </Section>

      <Section title="Screen & text">
        <Screenshot last={last("screenshot")} onTake={run("screenshot")} />
        <InlineSend
          icon={<MessageSquare className="size-4" />}
          placeholder="Show a message on the PC"
          button="Send"
          validate={(v) => (v.length <= 300 ? null : "Keep it under 300 characters")}
          onSend={(text) => send(device.id, "message", { text })}
        />
        <InlineSend
          icon={<Clipboard className="size-4" />}
          placeholder="Copy text to the PC's clipboard"
          button="Copy"
          validate={(v) => (v.length <= 5000 ? null : "Keep it under 5000 characters")}
          onSend={(text) => send(device.id, "clipboard", { text })}
        />
      </Section>

      <Section title="Wake from sleep">
        <label className="flex items-start justify-between gap-4">
          <span className="text-sm text-muted">
            Wake the PC for a moment every 10 minutes to pick up waiting commands. Uses a little battery on laptops.
          </span>
          <input
            type="checkbox"
            className="mt-1 size-5 accent-[var(--accent)]"
            checked={Boolean(info.wake_checks)}
            onChange={(e) => send(device.id, "wake_checks", { enabled: e.target.checked })}
          />
        </label>
      </Section>

      <Section title="Activity">
        <ul className="divide-y divide-line text-sm">
          {mine.slice(0, 8).map((c) => (
            <li key={c.id} className="flex items-center justify-between gap-3 py-2">
              <span className="truncate">{describeCommand(c)}</span>
              <span
                className={`shrink-0 ${
                  c.status === "succeeded"
                    ? "text-accent"
                    : c.status === "failed" || c.status === "expired"
                      ? "text-danger"
                      : "text-muted"
                }`}
                title={c.error ?? undefined}
              >
                {roundTripMs(c) != null ? `${roundTripMs(c)} ms` : statusText[c.status]} · {ago(c.created_at, now)}
              </span>
            </li>
          ))}
          {!mine.length && <li className="py-2 text-muted">Nothing yet.</li>}
        </ul>
      </Section>

      <DeviceSettings device={device} rename={rename} remove={remove} onRemoved={onBack} />
    </div>
  );
}

function VolumeSlider({ onSet }: { onSet: (level: number) => Promise<unknown> }) {
  const [level, setLevel] = useState(50);
  return (
    <div className="mt-3 flex items-center gap-3">
      <input
        type="range"
        min={0}
        max={100}
        step={5}
        value={level}
        onChange={(e) => setLevel(Number(e.target.value))}
        onPointerUp={() => onSet(level)}
        onKeyUp={() => onSet(level)}
        className="flex-1 accent-[var(--accent)]"
        aria-label="Set volume"
      />
      <span className="w-10 text-right font-mono text-sm text-muted">{level}%</span>
    </div>
  );
}

function InlineSend({
  icon,
  placeholder,
  button,
  validate,
  onSend,
}: {
  icon: React.ReactNode;
  placeholder: string;
  button: string;
  validate: (v: string) => string | null;
  onSend: (v: string) => Promise<unknown>;
}) {
  const [value, setValue] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="mt-3"
      onSubmit={async (e) => {
        e.preventDefault();
        const v = value.trim();
        if (!v) return;
        const problem = validate(v);
        if (problem) return setErr(problem);
        setBusy(true);
        try {
          await onSend(v);
          setValue("");
          setErr(null);
        } catch (x) {
          setErr(x instanceof Error ? x.message : "Failed");
        } finally {
          setBusy(false);
        }
      }}
    >
      <div className="flex gap-2">
        <div className="relative flex-1">
          <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted">{icon}</span>
          <input
            className={`${inputClass} pl-9`}
            placeholder={placeholder}
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />
        </div>
        <button className={ghostButton} disabled={busy || !value.trim()}>
          {button}
        </button>
      </div>
      {err && <p className="mt-1 text-sm text-danger">{err}</p>}
    </form>
  );
}

function Screenshot({ last, onTake }: { last?: Command; onTake: () => Promise<unknown> }) {
  const [url, setUrl] = useState<string | null>(null);
  const path = last?.status === "succeeded" ? (last.result?.path as string | undefined) : undefined;

  useEffect(() => {
    if (!path) return;
    let cancelled = false;
    getSupabase()
      .storage.from("screenshots")
      .createSignedUrl(path, 600)
      .then(({ data }) => {
        if (!cancelled) setUrl(data?.signedUrl ?? null);
      });
    return () => {
      cancelled = true;
    };
  }, [path]);

  return (
    <div className="space-y-3">
      {path && url && (
        <a href={url} target="_blank" rel="noreferrer" className="block overflow-hidden rounded-lg border border-line">
          {/* eslint-disable-next-line @next/next/no-img-element -- short-lived signed URL */}
          <img src={url} alt="Latest screenshot of the PC" className="w-full" />
        </a>
      )}
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        <Action
          icon={<Camera className="size-5" />}
          label="Take screenshot"
          onRun={onTake as () => Promise<void>}
          command={last}
        />
      </div>
    </div>
  );
}

function DeviceSettings({
  device,
  rename,
  remove,
  onRemoved,
}: {
  device: Device;
  rename: Props["rename"];
  remove: Props["remove"];
  onRemoved: () => void;
}) {
  const [name, setName] = useState(device.name);
  const [confirming, setConfirming] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  return (
    <Section title="Device">
      <form
        className="flex gap-2"
        onSubmit={async (e) => {
          e.preventDefault();
          try {
            await rename(device.id, name.trim());
            setErr(null);
          } catch (x) {
            setErr(x instanceof Error ? x.message : "Failed");
          }
        }}
      >
        <input
          className={inputClass}
          value={name}
          maxLength={60}
          onChange={(e) => setName(e.target.value)}
          aria-label="Device name"
        />
        <button className={ghostButton} disabled={!name.trim() || name.trim() === device.name}>
          Rename
        </button>
      </form>
      <p className="mt-3 text-xs text-muted">
        {[device.hostname, device.platform, device.agent_version && `agent ${device.agent_version}`]
          .filter(Boolean)
          .join(" · ")}
      </p>
      <button
        onClick={async () => {
          if (!confirming) return setConfirming(true);
          try {
            await remove(device.id);
            onRemoved();
          } catch (x) {
            setErr(x instanceof Error ? x.message : "Failed");
          }
        }}
        onBlur={() => setConfirming(false)}
        className="mt-3 inline-flex items-center gap-2 text-sm text-danger hover:underline"
      >
        <Trash2 className="size-4" />
        {confirming ? "Tap again: remove and uninstall the agent" : "Remove this PC"}
      </button>
      {err && <p className="mt-1 text-sm text-danger">{err}</p>}
    </Section>
  );
}
