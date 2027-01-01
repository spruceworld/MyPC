import { Logo } from "@/components/logo";
import { LoginButton } from "./login-button";

const features = [
  { title: "Works anywhere", body: "Mobile data, hotel Wi-Fi, another country. No port forwarding, no VPN." },
  { title: "One tap", body: "Shut down, restart, sleep, lock, volume, media keys, apps and screenshots." },
  { title: "Yours only", body: "Google sign-in, per-device keys, and commands your PC can't be tricked into." },
];

export default function Home() {
  return (
    <main className="mx-auto flex w-full max-w-5xl flex-1 flex-col px-6 pb-10 pt-[max(1.5rem,env(safe-area-inset-top))]">
      <header className="flex items-center justify-between py-2">
        <Logo />
        <a href="https://github.com/spruceworld/MyPC" className="text-sm text-muted hover:text-text">
          GitHub
        </a>
      </header>

      <section className="flex flex-1 flex-col items-center justify-center gap-8 py-16 text-center">
        <div className="relative">
          <div className="absolute inset-0 -z-10 rounded-full bg-accent/20 blur-3xl" />
          <div className="grid size-20 place-items-center rounded-3xl border border-line bg-panel">
            <span className="size-3 rounded-full bg-accent dot-online" />
          </div>
        </div>
        <div className="space-y-4">
          <h1 className="text-balance text-4xl font-semibold tracking-tight sm:text-6xl">Your PC, in your pocket.</h1>
          <p className="mx-auto max-w-md text-pretty text-lg text-muted">
            Control your computer from your phone, from anywhere in the world.
          </p>
        </div>
        <LoginButton />
      </section>

      <section className="grid gap-3 sm:grid-cols-3">
        {features.map((f) => (
          <div key={f.title} className="rounded-2xl border border-line bg-panel p-5">
            <h2 className="font-medium">{f.title}</h2>
            <p className="mt-1 text-sm text-muted">{f.body}</p>
          </div>
        ))}
      </section>

      <footer className="mt-10 flex justify-center gap-6 text-sm text-muted">
        <a href="/privacy" className="hover:text-text">
          Privacy
        </a>
        <a href="/terms" className="hover:text-text">
          Terms
        </a>
      </footer>
    </main>
  );
}
