"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import type { User } from "@supabase/supabase-js";
import { getSupabase } from "@/lib/supabase/client";
import type { Command, CommandType, Device } from "@/lib/types";

const DEVICE_COLUMNS = "id, user_id, name, platform, hostname, agent_version, state, info, last_seen_at, created_at";
const COMMAND_COLUMNS = "id, device_id, type, params, status, result, error, created_at, completed_at";

/**
 * Signed-in user, their devices and recent commands, kept live with
 * Supabase Realtime (row level security filters what each user receives).
 */
export function useLiveData() {
  const [user, setUser] = useState<User | null>(null);
  const [devices, setDevices] = useState<Device[] | null>(null);
  const [commands, setCommands] = useState<Command[]>([]);
  const [error, setError] = useState<string | null>(null);
  const router = useRouter();

  useEffect(() => {
    const supabase = getSupabase();
    let cancelled = false;
    let channel: ReturnType<typeof supabase.channel> | null = null;

    async function load(uid: string) {
      const [d, c] = await Promise.all([
        supabase.from("devices").select(DEVICE_COLUMNS).order("created_at"),
        supabase.from("commands").select(COMMAND_COLUMNS).order("created_at", { ascending: false }).limit(60),
      ]);
      if (cancelled) return;
      if (d.error || c.error) setError((d.error ?? c.error)!.message);
      setDevices((d.data as Device[]) ?? []);
      setCommands((c.data as Command[]) ?? []);

      channel = supabase
        .channel(`user-${uid}`)
        .on(
          "postgres_changes",
          { event: "*", schema: "public", table: "devices", filter: `user_id=eq.${uid}` },
          (p) => {
            if (p.eventType === "DELETE") {
              setDevices((xs) => (xs ?? []).filter((x) => x.id !== (p.old as Device).id));
            } else {
              const row = p.new as Device;
              setDevices((xs) => {
                const list = xs ?? [];
                return list.some((x) => x.id === row.id)
                  ? list.map((x) => (x.id === row.id ? row : x))
                  : [...list, row];
              });
            }
          },
        )
        .on(
          "postgres_changes",
          { event: "*", schema: "public", table: "commands", filter: `user_id=eq.${uid}` },
          (p) => {
            if (p.eventType === "DELETE") {
              setCommands((xs) => xs.filter((x) => x.id !== (p.old as Command).id));
            } else {
              const row = p.new as Command;
              setCommands((xs) =>
                xs.some((x) => x.id === row.id)
                  ? xs.map((x) => (x.id === row.id ? row : x))
                  : [row, ...xs].slice(0, 100),
              );
            }
          },
        )
        .subscribe();
    }

    supabase.auth.getUser().then(({ data }) => {
      if (cancelled) return;
      if (!data.user) {
        router.replace("/");
        return;
      }
      setUser(data.user);
      load(data.user.id);
    });

    // Realtime drops while a phone is in the background; catch up on return.
    const onVisible = () => {
      if (document.visibilityState !== "visible") return;
      supabase.auth.getUser().then(({ data }) => {
        if (!cancelled && data.user) {
          supabase
            .from("devices")
            .select(DEVICE_COLUMNS)
            .order("created_at")
            .then((r) => {
              if (!cancelled && r.data) setDevices(r.data as Device[]);
            });
        }
      });
    };
    document.addEventListener("visibilitychange", onVisible);

    return () => {
      cancelled = true;
      document.removeEventListener("visibilitychange", onVisible);
      if (channel) supabase.removeChannel(channel);
    };
  }, [router]);

  // Pairing the same PC again leaves its old entry behind, forever offline.
  // Remove entries superseded by a newer pairing of the same PC.
  useEffect(() => {
    const stale = supersededDevices(devices ?? []);
    if (!stale.length) return;
    const ids = stale.map((d) => d.id);
    getSupabase()
      .from("devices")
      .delete()
      .in("id", ids)
      .then(({ error }) => {
        if (!error) setDevices((xs) => (xs ?? []).filter((x) => !ids.includes(x.id)));
      });
  }, [devices]);

  const send = useCallback(async (deviceId: string, type: CommandType, params: Record<string, unknown> = {}) => {
    const { data, error } = await getSupabase()
      .from("commands")
      .insert({ device_id: deviceId, type, params })
      .select(COMMAND_COLUMNS)
      .single();
    if (error) throw new Error(error.message);
    const row = data as Command;
    setCommands((xs) => (xs.some((x) => x.id === row.id) ? xs : [row, ...xs]));
    return row;
  }, []);

  const rename = useCallback(async (deviceId: string, name: string) => {
    const { error } = await getSupabase().from("devices").update({ name }).eq("id", deviceId);
    if (error) throw new Error(error.message);
    setDevices((xs) => (xs ?? []).map((x) => (x.id === deviceId ? { ...x, name } : x)));
  }, []);

  const remove = useCallback(async (deviceId: string) => {
    const { error } = await getSupabase().from("devices").delete().eq("id", deviceId);
    if (error) throw new Error(error.message);
    setDevices((xs) => (xs ?? []).filter((x) => x.id !== deviceId));
  }, []);

  return { user, devices, commands, error, send, rename, remove };
}

/** Re-renders every few seconds so "last seen" and presence stay current. */
export function useNow(intervalMs = 5000) {
  // Starts at 0 so the prerendered shell never bakes in a build-time clock.
  const [now, setNow] = useState(0);
  useEffect(() => {
    const tick = () => setNow(Date.now());
    const first = setTimeout(tick, 0);
    const t = setInterval(tick, intervalMs);
    return () => {
      clearTimeout(first);
      clearInterval(t);
    };
  }, [intervalMs]);
  return now;
}

/** Entries for a PC (same hostname) that a later pairing replaced. */
export function supersededDevices(devices: Device[]): Device[] {
  return devices.filter((d) =>
    devices.some(
      (newer) =>
        newer.id !== d.id &&
        d.hostname != null &&
        newer.hostname === d.hostname &&
        newer.created_at > d.created_at &&
        (!d.last_seen_at || d.last_seen_at <= newer.created_at),
    ),
  );
}
