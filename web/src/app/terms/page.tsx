import type { Metadata } from "next";
import { Contact, LegalPage } from "@/components/legal-page";

export const metadata: Metadata = { title: "Terms of use · MyPC" };

export default function Terms() {
  return (
    <LegalPage title="Terms of use" updated="2 January 2027">
      <p>
        These terms apply when you use MyPC, the website and the Windows program, operated by Aarit Poddar
        (@iblameaarit), India. By signing in you agree to them. If you don&apos;t agree, don&apos;t use MyPC.
      </p>

      <h2>1. What MyPC is</h2>
      <p>
        MyPC lets you send commands (such as shut down, restart, sleep, lock, volume, media and presentation keys,
        opening apps and links, clipboard text and screenshots) from a browser to Windows PCs you have paired. It is
        free, and provided as a personal project, not a commercial service.
      </p>

      <h2>2. Your account and your PCs</h2>
      <ul>
        <li>You must be 18 or older, or have a parent&apos;s or guardian&apos;s consent.</li>
        <li>
          Pair only PCs that you own, or that you are clearly allowed to control by the owner and anyone who uses them.
          Controlling or screenshotting someone else&apos;s PC without permission may be a crime under the Information
          Technology Act, 2000.
        </li>
        <li>
          Keep your Google account secure. Anyone who can sign in to it can control your PCs. Remove a PC from the
          dashboard at once if you lose control of it or give it away.
        </li>
        <li>
          You are responsible for the commands you send and their effects, including unsaved work closed by a remote
          shutdown.
        </li>
      </ul>

      <h2>3. Acceptable use</h2>
      <p>Don&apos;t use MyPC to:</p>
      <ul>
        <li>access, monitor or disrupt devices or people without authorisation;</li>
        <li>break the law, or harass, spy on or harm anyone;</li>
        <li>attack, overload, reverse-engineer for abuse, or try to get around the security of the service;</li>
        <li>send content you have no right to send.</li>
      </ul>
      <p>We may suspend or delete accounts that break these terms.</p>

      <h2>4. The Windows program</h2>
      <p>
        The MyPC program installs a Windows service that starts with Windows, plus a small helper in each signed-in
        session. It connects out to MyPC&apos;s servers and accepts only signed commands for the PC it is paired with.
        You can remove it at any time in Windows Settings → Apps. Its source code is public on GitHub.
      </p>

      <h2>5. Availability and limits</h2>
      <ul>
        <li>
          MyPC needs the PC to be on (or asleep with wake checks), connected to the internet and running the program. It
          can&apos;t turn on a PC that is fully shut down.
        </li>
        <li>
          We aim for fast, reliable operation but don&apos;t promise the service will always be available, error-free or
          fast. It depends on your internet connections and on third-party providers (Supabase, Vercel, Google).
        </li>
        <li>Features may change, and the service may be discontinued with reasonable notice.</li>
      </ul>

      <h2>6. No warranty; limitation of liability</h2>
      <p>
        MyPC is provided &quot;as is&quot; and &quot;as available&quot;, without warranties of any kind. To the extent
        Indian law allows, the operator is not liable for indirect or consequential loss, lost data or unsaved work, or
        loss caused by misuse of your account. Total liability for any claim is limited to ₹1,000. Nothing in these
        terms limits liability that can&apos;t be limited by law.
      </p>

      <h2>7. Privacy</h2>
      <p>
        How MyPC handles personal data is set out in the <a href="/privacy">Privacy policy</a>, which forms part of
        these terms.
      </p>

      <h2>8. Law and disputes</h2>
      <p>
        These terms are governed by the laws of India. Please contact <Contact /> first so we can try to resolve any
        problem. Otherwise, the courts of India have jurisdiction.
      </p>

      <h2>9. Changes</h2>
      <p>
        We may update these terms. If a change matters, we&apos;ll update the date above and show a notice in the app.
        Continuing to use MyPC after that means you accept the new terms.
      </p>
    </LegalPage>
  );
}
