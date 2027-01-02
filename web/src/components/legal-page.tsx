import type { ReactNode } from "react";
import Link from "next/link";
import { Logo } from "./logo";

const CONTACT = process.env.NEXT_PUBLIC_CONTACT_EMAIL;

export function Contact() {
  return CONTACT ? (
    <a href={`mailto:${CONTACT}`} className="underline">
      {CONTACT}
    </a>
  ) : (
    <>the operator of this site</>
  );
}

export function LegalPage({ title, updated, children }: { title: string; updated: string; children: ReactNode }) {
  return (
    <main className="mx-auto w-full max-w-2xl px-6 pb-16 pt-[max(1.5rem,env(safe-area-inset-top))]">
      <header className="py-2">
        <Link href="/">
          <Logo />
        </Link>
      </header>
      <article className="mt-10 space-y-5 text-[15px] leading-relaxed text-text/90 [&_h2]:mt-8 [&_h2]:text-lg [&_h2]:font-semibold [&_h2]:text-text [&_li]:ml-5 [&_li]:list-disc [&_ul]:space-y-1 [&_a]:underline">
        <h1 className="text-3xl font-semibold tracking-tight text-text">{title}</h1>
        <p className="text-sm text-muted">Last updated {updated}</p>
        {children}
      </article>
    </main>
  );
}
