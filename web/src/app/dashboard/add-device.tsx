"use client";

import { useEffect, useState } from "react";
import { CheckCircle2, Copy, Download } from "lucide-react";
import { getSupabase } from "@/lib/supabase/client";
import { AGENT_DOWNLOAD_URL } from "@/lib/env";
import type { Device } from "@/lib/types";
import { Sheet, ghostButton, inputClass, primaryButton } from "./ui";

type Pairing = { code: string; expiresAt: number; name: string; startedAt: number };

export function AddDevice({
  open,
  onClose,
  devices,
  onPaired,
}: {
  open: boolean;
  onClose: () => void;
  devices: Device[];
  onPaired: (id: string) => void;
}) {
  const [name, setName] = useState("");
  const [pairing, setPairing] = useState<Pairing | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [now, setNow] = useState(0);

  useEffect(() => {
    if (!pairing) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [pairing]);

  // The new device shows up through realtime once the PC redeems the code.
  const paired = pairing
    ? devices.find((d) => d.name === pairing.name && new Date(d.created_at).getTime() >= pairing.startedAt - 5000)
    : undefined;

  function close() {
    setPairing(null);
    setName("");
    setError(null);
    onClose();
  }

  async function create() {
    setBusy(true);
    setError(null);
    const { data, error } = await getSupabase().rpc("create_pairing_code", { p_device_name: name.trim() || "My PC" });
    setBusy(false);
    if (error) return setError(error.message);
    const row = (Array.isArray(data) ? data[0] : data) as { code: string; expires_at: string };
    const started = Date.now();
    setNow(started);
    setPairing({
      code: row.code,
      expiresAt: new Date(row.expires_at).getTime(),
      name: name.trim() || "My PC",
      startedAt: started,
    });
  }

  const pretty = pairing ? `${pairing.code.slice(0, 4)}-${pairing.code.slice(4)}` : "";
  const left = pairing ? Math.max(0, Math.round((pairing.expiresAt - now) / 1000)) : 0;

  return (
    <Sheet open={open} onClose={close} title={paired ? "Connected" : "Add a PC"}>
      {paired ? (
        <div className="space-y-5 text-center">
          <CheckCircle2 className="mx-auto size-12 text-accent" />
          <p>
            <span className="font-medium">{paired.name}</span> is connected. You can control it from here now.
          </p>
          <button
            className={`${primaryButton} w-full`}
            onClick={() => {
              onPaired(paired.id);
              close();
            }}
          >
            Open controls
          </button>
        </div>
      ) : !pairing ? (
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            create();
          }}
        >
          <label className="block space-y-2">
            <span className="text-sm text-muted">Name</span>
            <input
              className={inputClass}
              placeholder="Gaming PC, Work laptop…"
              value={name}
              maxLength={60}
              onChange={(e) => setName(e.target.value)}
              autoFocus
            />
          </label>
          {error && <p className="text-sm text-danger">{error}</p>}
          <button className={`${primaryButton} w-full`} disabled={busy}>
            {busy ? "Creating code…" : "Get pairing code"}
          </button>
        </form>
      ) : (
        <div className="space-y-5">
          <ol className="space-y-4 text-[15px]">
            <li className="flex gap-3">
              <Step n={1} />
              <div className="flex-1 space-y-2">
                <p>On the PC, download and run the MyPC agent.</p>
                {AGENT_DOWNLOAD_URL ? (
                  <a href={AGENT_DOWNLOAD_URL} className={`${ghostButton} h-9 text-sm`}>
                    <Download className="size-4" /> mypc-agent.exe
                  </a>
                ) : (
                  <p className="text-sm text-warn">No download URL configured.</p>
                )}
                <p className="text-xs text-muted">
                  Windows may warn about an unknown publisher: choose More info → Run anyway.
                </p>
              </div>
            </li>
            <li className="flex gap-3">
              <Step n={2} />
              <div className="flex-1 space-y-2">
                <p>Enter this code when it asks:</p>
                <button
                  onClick={() => {
                    navigator.clipboard?.writeText(pairing.code);
                    setCopied(true);
                    setTimeout(() => setCopied(false), 1500);
                  }}
                  className="flex w-full items-center justify-between rounded-xl border border-line bg-panel-2 px-4 py-3 font-mono text-2xl tracking-[0.2em]"
                >
                  {pretty}
                  <Copy className={`size-4 ${copied ? "text-accent" : "text-muted"}`} />
                </button>
                <p className="text-xs text-muted">
                  {left > 0
                    ? `Expires in ${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`
                    : "Expired. Close and try again."}
                </p>
              </div>
            </li>
          </ol>
          <p className="flex items-center gap-2 text-sm text-muted">
            <span className="size-2 animate-pulse rounded-full bg-accent" /> Waiting for the PC…
          </p>
        </div>
      )}
    </Sheet>
  );
}

function Step({ n }: { n: number }) {
  return (
    <span className="grid size-6 shrink-0 place-items-center rounded-full bg-panel-2 text-xs font-medium text-muted">
      {n}
    </span>
  );
}
