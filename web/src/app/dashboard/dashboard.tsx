"use client";

import { useState } from "react";
import { ChevronRight, Laptop, Plus } from "lucide-react";
import { Logo } from "@/components/logo";
import { ago, presenceLabel, presenceOf } from "@/lib/presence";
import { AddDevice } from "./add-device";
import { DeviceDetail } from "./device-detail";
import { NowContext, PresenceDot, primaryButton } from "./ui";
import { useLiveData, useNow } from "./use-live-data";

export function Dashboard() {
  const { user, devices, commands, error, send, rename, remove } = useLiveData();
  const now = useNow();
  const [selected, setSelected] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);

  const list = devices ?? [];
  // On wide screens, show the first PC by default; on phones, start at the list.
  const current = list.find((d) => d.id === selected) ?? null;
  const desktopCurrent = current ?? list[0] ?? null;

  const avatar = user?.user_metadata?.avatar_url as string | undefined;
  const firstName = ((user?.user_metadata?.full_name as string | undefined) ?? "").split(" ")[0];

  return (
    <NowContext value={now}>
      <div className="mx-auto flex w-full max-w-6xl flex-1 flex-col px-4 pb-10 pt-[max(1rem,env(safe-area-inset-top))] sm:px-6">
        <header className="flex items-center justify-between py-2">
          <Logo />
          <form action="/auth/signout" method="post" className="flex items-center gap-3">
            {avatar && (
              // eslint-disable-next-line @next/next/no-img-element -- Google avatar
              <img
                src={avatar}
                alt=""
                className="size-8 rounded-full border border-line"
                referrerPolicy="no-referrer"
              />
            )}
            <button className="text-sm text-muted hover:text-text">Sign out</button>
          </form>
        </header>

        {error && (
          <p className="mt-4 rounded-xl border border-danger/40 bg-danger/10 px-4 py-3 text-sm text-danger">{error}</p>
        )}

        {devices === null ? (
          <div className="mt-10 space-y-3">
            {[0, 1].map((i) => (
              <div key={i} className="h-20 animate-pulse rounded-2xl bg-panel" />
            ))}
          </div>
        ) : list.length === 0 ? (
          <Empty name={firstName} onAdd={() => setAdding(true)} />
        ) : (
          <div className="mt-6 grid gap-6 md:grid-cols-[300px_1fr]">
            <aside className={`${current ? "hidden md:block" : ""} space-y-2`}>
              <div className="flex items-center justify-between pb-1">
                <h1 className="text-sm font-medium text-muted">Your devices</h1>
                <button
                  onClick={() => setAdding(true)}
                  className="inline-flex items-center gap-1 text-sm text-muted hover:text-text"
                >
                  <Plus className="size-4" /> Add
                </button>
              </div>
              {list.map((d) => {
                const p = presenceOf(d, now);
                const active = d.id === desktopCurrent?.id;
                return (
                  <button
                    key={d.id}
                    onClick={() => setSelected(d.id)}
                    className={`flex w-full items-center gap-3 rounded-2xl border p-4 text-left transition ${
                      active ? "md:border-muted/50 md:bg-panel-2" : ""
                    } border-line bg-panel hover:bg-panel-2`}
                  >
                    <span className="grid size-10 place-items-center rounded-xl bg-panel-2">
                      <Laptop className="size-5 text-text/80" />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium">{d.name}</span>
                      <span className="flex items-center gap-2 text-sm text-muted">
                        <PresenceDot presence={p} />
                        {p === "offline" ? `Seen ${ago(d.last_seen_at, now)}` : presenceLabel[p]}
                      </span>
                    </span>
                    <ChevronRight className="size-4 text-muted md:hidden" />
                  </button>
                );
              })}
            </aside>

            <main className={current ? "" : "hidden md:block"}>
              {desktopCurrent && (
                <DeviceDetail
                  key={desktopCurrent.id}
                  device={current ?? desktopCurrent}
                  commands={commands}
                  now={now}
                  onBack={() => setSelected(null)}
                  send={send}
                  rename={rename}
                  remove={remove}
                />
              )}
            </main>
          </div>
        )}

        <AddDevice open={adding} onClose={() => setAdding(false)} devices={list} onPaired={(id) => setSelected(id)} />
      </div>
    </NowContext>
  );
}

function Empty({ name, onAdd }: { name: string; onAdd: () => void }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-6 py-20 text-center">
      <div className="grid size-16 place-items-center rounded-2xl border border-line bg-panel">
        <Laptop className="size-7 text-muted" />
      </div>
      <div className="space-y-2">
        <h1 className="text-2xl font-semibold tracking-tight">
          {name ? `Welcome, ${name}.` : "Welcome."} Add your first PC.
        </h1>
        <p className="mx-auto max-w-sm text-muted">
          Install the small MyPC agent on your Windows PC, enter a code, and control it from this page on any device.
        </p>
      </div>
      <button onClick={onAdd} className={primaryButton}>
        <Plus className="size-4" /> Add a PC
      </button>
    </div>
  );
}
