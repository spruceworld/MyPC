"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Sheet, ghostButton, inputClass } from "./ui";

/** Account deletion, behind a typed confirmation. */
export function DeleteAccount() {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const router = useRouter();

  async function remove() {
    setBusy(true);
    setErr(null);
    const res = await fetch("/api/account/delete", { method: "POST" });
    if (res.ok) {
      router.replace("/");
      return;
    }
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    setErr(body.error ?? "Couldn't delete the account. Try again.");
    setBusy(false);
  }

  return (
    <>
      <button onClick={() => setOpen(true)} className="text-xs text-muted hover:text-danger">
        Delete account
      </button>
      <Sheet open={open} onClose={() => setOpen(false)} title="Delete your account">
        <div className="space-y-4 text-[15px]">
          <p>
            This permanently deletes your MyPC account, every paired PC, its access key, your command history and your
            screenshots. Your PCs stop accepting commands at once. This can&apos;t be undone.
          </p>
          <p className="text-sm text-muted">
            To also remove the program from a PC, uninstall MyPC in Windows Settings → Apps.
          </p>
          <input
            className={inputClass}
            placeholder="Type DELETE to confirm"
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            autoComplete="off"
          />
          {err && <p className="text-sm text-danger">{err}</p>}
          <button
            disabled={typed !== "DELETE" || busy}
            onClick={remove}
            className={`${ghostButton} h-10 w-full border-danger/60 text-danger disabled:opacity-40`}
          >
            {busy ? "Deleting…" : "Delete my account"}
          </button>
        </div>
      </Sheet>
    </>
  );
}
