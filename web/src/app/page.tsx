import Link from "next/link";
import { Computer } from "@/components/computer";
import { InstallApp } from "@/components/install-app";
import { Logo } from "@/components/logo";
import { LoginButton } from "./login-button";

const features = [
  { title: "Works anywhere", body: "Mobile data, hotel Wi-Fi, another country. No port forwarding, no VPN." },
  { title: "Instant", body: "Commands reach your PC in a fraction of a second, with the round trip shown." },
  { title: "Yours only", body: "Google sign-in, per-device keys, and signed commands your PC verifies." },
];

export default function Home() {
  return (
    <main className="mx-auto flex w-full max-w-5xl flex-1 flex-col px-6 pb-10 pt-[max(1.5rem,env(safe-area-inset-top))]">
      <header className="flex items-center justify-between py-2">
        <Logo />
        <InstallApp />
      </header>

      <section className="flex flex-1 flex-col items-center justify-center gap-10 py-16 text-center">
        <Computer className="h-24 w-auto text-white sm:h-28" />
        <div className="space-y-4">
          <h1 className="text-balance text-4xl font-semibold tracking-tight sm:text-6xl">Your PC, in your pocket.</h1>
          <p className="mx-auto max-w-md text-pretty text-lg text-muted">
            Control your computer from your phone, from anywhere in the world.
          </p>
        </div>
        <LoginButton />
      </section>

      <section className="grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-3">
        {features.map((f) => (
          <div key={f.title} className="bg-bg p-5">
            <h2 className="font-medium">{f.title}</h2>
            <p className="mt-1 text-sm text-muted">{f.body}</p>
          </div>
        ))}
      </section>

      <footer className="mt-8 flex justify-center gap-6 text-sm text-muted">
        <Link href="/privacy" className="hover:text-text">
          Privacy
        </Link>
        <Link href="/terms" className="hover:text-text">
          Terms
        </Link>
      </footer>
    </main>
  );
}
