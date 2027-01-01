import type { Command, CommandType } from "./types";

export const commandLabel: Record<CommandType, string> = {
  ping: "Ping",
  shutdown: "Shut down",
  restart: "Restart",
  cancel_shutdown: "Cancel shutdown",
  sleep: "Sleep",
  hibernate: "Hibernate",
  lock: "Lock",
  sign_out: "Sign out",
  volume: "Volume",
  media: "Media",
  open_app: "Open app",
  open_url: "Open link",
  screenshot: "Screenshot",
  message: "Message",
  wake_checks: "Wake checks",
  keys: "Key",
  clipboard: "Clipboard",
};

export function describeCommand(c: Pick<Command, "type" | "params">): string {
  const p = c.params as Record<string, string | number | boolean | undefined>;
  switch (c.type) {
    case "volume":
      return p.action === "set" ? `Volume ${p.level}%` : `Volume ${p.action}`;
    case "media":
      return { play_pause: "Play / pause", next: "Next track", prev: "Previous track" }[String(p.key)] ?? "Media";
    case "open_app":
      return `Open ${p.name ?? p.id}`;
    case "open_url":
      return `Open ${String(p.url)
        .replace(/^https?:\/\//, "")
        .slice(0, 40)}`;
    case "message":
      return `Message: “${String(p.text).slice(0, 40)}”`;
    case "keys":
      return keyLabel[String(p.key)] ?? "Key";
    case "clipboard":
      return `Clipboard: “${String(p.text).slice(0, 30)}”`;
    case "wake_checks":
      return p.enabled ? "Turn on wake checks" : "Turn off wake checks";
    case "shutdown":
    case "restart":
      return Number(p.delay) > 0
        ? `${commandLabel[c.type]} in ${Math.round(Number(p.delay) / 60)} min`
        : commandLabel[c.type];
    default:
      return commandLabel[c.type];
  }
}

export const keyLabel: Record<string, string> = {
  left: "Previous slide",
  right: "Next slide",
  up: "Up",
  down: "Down",
  space: "Space",
  enter: "Enter",
  escape: "Esc",
  f5: "Start slideshow",
  show_desktop: "Show desktop",
  alt_tab: "Switch window",
};

/** Queue to result, measured on the database clock, in ms. */
export function roundTripMs(c: Pick<Command, "created_at" | "completed_at" | "status">): number | null {
  if (c.status !== "succeeded" || !c.completed_at) return null;
  const ms = new Date(c.completed_at).getTime() - new Date(c.created_at).getTime();
  return ms >= 0 && ms < 120_000 ? ms : null;
}

export const statusText: Record<Command["status"], string> = {
  pending: "Waiting for PC",
  delivered: "Running",
  succeeded: "Done",
  failed: "Failed",
  expired: "PC didn't respond",
};
