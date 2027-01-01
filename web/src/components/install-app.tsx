"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { Download, X } from "lucide-react";

type InstallPrompt = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: string }> };

// Chrome fires beforeinstallprompt once, possibly before React mounts, so
// capture it at module load and share it.
let deferred: InstallPrompt | null = null;
const listeners = new Set<() => void>();
const notify = () => listeners.forEach((l) => l());
if (typeof window !== "undefined") {
  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault();
    deferred = e as InstallPrompt;
    notify();
  });
  window.addEventListener("appinstalled", () => {
    deferred = null;
    notify();
  });
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

/** Registers the service worker once per page load. */
export function PwaRegister() {
  useEffect(() => {
    if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
  }, []);
  return null;
}

/**
 * "Install app" button. One tap on Android/desktop Chrome and Edge; on
 * iPhone (no install API) it shows the two-step Share → Add to Home Screen.
 * Hidden when already running as an installed app.
 */
export function InstallApp({ className = "" }: { className?: string }) {
  const prompt = useSyncExternalStore(
    subscribe,
    () => deferred,
    () => null,
  );
  const standalone = useSyncExternalStore(
    () => () => {},
    () => window.matchMedia("(display-mode: standalone)").matches,
    () => true, // render nothing on the server
  );
  const [help, setHelp] = useState(false);

  if (standalone) return null;

  async function install() {
    if (prompt) {
      await prompt.prompt();
      await prompt.userChoice;
      deferred = null;
      notify();
    } else {
      setHelp(true);
    }
  }

  const ios = typeof navigator !== "undefined" && /iphone|ipad|ipod/i.test(navigator.userAgent);

  return (
    <>
      <button
        onClick={install}
        className={`inline-flex items-center gap-1.5 rounded-lg border border-line px-3 py-1.5 text-sm text-text transition-colors hover:bg-panel ${className}`}
      >
        <Download className="size-4" /> Install app
      </button>
      {help && (
        <div
          className="fixed inset-0 z-50 flex items-end justify-center bg-black/80 sm:items-center"
          onClick={() => setHelp(false)}
        >
          <div
            className="w-full max-w-sm rounded-t-xl border border-line bg-bg p-6 pb-[max(1.5rem,env(safe-area-inset-bottom))] sm:rounded-xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-lg font-semibold">Install MyPC</h2>
              <button onClick={() => setHelp(false)} className="p-1 text-muted hover:text-text" aria-label="Close">
                <X className="size-5" />
              </button>
            </div>
            <ol className="list-decimal space-y-2 pl-5 text-[15px]">
              {ios ? (
                <>
                  <li>Tap the Share button in Safari.</li>
                  <li>Tap Add to Home Screen, then Add.</li>
                </>
              ) : (
                <>
                  <li>Open the browser menu (⋮).</li>
                  <li>Tap Install app or Add to Home screen.</li>
                </>
              )}
            </ol>
          </div>
        </div>
      )}
    </>
  );
}
