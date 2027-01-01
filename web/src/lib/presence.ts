import type { Device, Presence } from "./types";

// Agents 2.1+ heartbeat every 15 s (older ones every 30 s). Call a PC offline
// soon after it goes quiet, so presses aren't sent into the void.
const ONLINE_WINDOW_MS = 50_000;
const TRANSITION_WINDOW_MS = 180_000;

export function presenceOf(d: Device, now: number): Presence {
  const age = d.last_seen_at ? now - new Date(d.last_seen_at).getTime() : Infinity;
  if (d.state === "sleeping") return "sleeping";
  if ((d.state === "shutting_down" || d.state === "restarting") && age < TRANSITION_WINDOW_MS) return d.state;
  if (d.state === "online" && age < ONLINE_WINDOW_MS) return "online";
  return "offline";
}

export const presenceLabel: Record<Presence, string> = {
  online: "Online",
  sleeping: "Asleep",
  shutting_down: "Shutting down",
  restarting: "Restarting",
  offline: "Offline",
};

export function ago(iso: string | null, now: number): string {
  if (!iso) return "never";
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000));
  if (s < 10) return "just now";
  if (s < 60) return `${s}s ago`;
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  if (h < 48) return `${h} h ago`;
  return `${Math.round(h / 24)} days ago`;
}

export function uptime(sec?: number): string | null {
  if (sec == null) return null;
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d) return `${d}d ${h}h`;
  if (h) return `${h}h ${m}m`;
  return `${m}m`;
}
