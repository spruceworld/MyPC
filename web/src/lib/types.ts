export type DeviceState = "online" | "sleeping" | "shutting_down" | "restarting" | "off";

export type DeviceInfo = {
  os?: string;
  uptime_sec?: number;
  battery?: { percent: number; charging: boolean } | null;
  memory?: { used_pct: number; total_mb: number };
  apps?: { id: string; name: string }[];
  wake_checks?: boolean;
  last_crash?: string;
  signed_in?: boolean;
  user?: string;
};

export type Device = {
  id: string;
  user_id: string;
  name: string;
  platform: string | null;
  hostname: string | null;
  agent_version: string | null;
  state: DeviceState;
  info: DeviceInfo;
  last_seen_at: string | null;
  created_at: string;
};

export type CommandType =
  | "ping"
  | "shutdown"
  | "restart"
  | "cancel_shutdown"
  | "sleep"
  | "hibernate"
  | "lock"
  | "sign_out"
  | "volume"
  | "media"
  | "open_app"
  | "open_url"
  | "screenshot"
  | "message"
  | "wake_checks"
  | "keys"
  | "clipboard";

export type CommandStatus = "pending" | "delivered" | "succeeded" | "failed" | "expired";

export type Command = {
  id: string;
  device_id: string;
  type: CommandType;
  params: Record<string, unknown>;
  status: CommandStatus;
  result: Record<string, unknown> | null;
  error: string | null;
  created_at: string;
  completed_at: string | null;
};

export type Presence = "online" | "sleeping" | "shutting_down" | "restarting" | "offline";
