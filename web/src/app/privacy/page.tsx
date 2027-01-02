import type { Metadata } from "next";
import { Contact, LegalPage } from "@/components/legal-page";

export const metadata: Metadata = { title: "Privacy policy · MyPC" };

export default function Privacy() {
  return (
    <LegalPage title="Privacy policy" updated="2 January 2027">
      <p>
        MyPC lets you control Windows PCs you own from your phone or any browser. This policy explains what personal
        data MyPC processes, why, where it is kept, how long, and the rights you have. It is written to meet
        India&apos;s Digital Personal Data Protection Act, 2023 (&quot;DPDP Act&quot;) and the rules made under it.
      </p>

      <h2>1. Who is responsible</h2>
      <p>
        MyPC is operated by Aarit Poddar (@iblameaarit), India, who is the Data Fiduciary for the personal data
        described here. For any privacy question, request or complaint, contact <Contact />. That address also reaches
        the person handling grievances.
      </p>

      <h2>2. What we process, and why</h2>
      <ul>
        <li>
          <strong>Google account basics</strong>: name, email address and profile picture, received when you sign in
          with Google. <em>Purpose:</em> to sign you in and show who is signed in. We never see your Google password and
          get no access to your Gmail, Drive or contacts.
        </li>
        <li>
          <strong>Paired PCs</strong>: the name you give each PC, its computer name, Windows version, the signed-in
          Windows user name, MyPC version, battery level, memory use, uptime, whether someone is signed in, the apps you
          allowed it to open, when it was last online, and diagnostic crash reports from MyPC itself. <em>Purpose:</em>{" "}
          to show your PCs and their status, and to keep MyPC working.
        </li>
        <li>
          <strong>Commands</strong>: each command you send (for example &quot;lock&quot; or &quot;volume 40%&quot;),
          including any link, message or clipboard text you type, and its result. <em>Purpose:</em> to deliver the
          command to your PC and show whether it worked.
        </li>
        <li>
          <strong>Screenshots</strong>: only when you press &quot;Take screenshot&quot;. <em>Purpose:</em> to show you
          your PC&apos;s screen.
        </li>
        <li>
          <strong>Technical logs</strong> kept by our hosting providers (such as IP addresses and request times) for
          security and to keep the service running.
        </li>
      </ul>
      <p>
        We process this data on the basis of your consent, which you give by signing in and pairing a PC, and only for
        the purposes above. You can withdraw consent at any time by removing a PC or deleting your account (section 6).
      </p>

      <h2>3. What MyPC never does</h2>
      <ul>
        <li>No selling or renting of data, no advertising, no tracking cookies, no use of your data to train AI.</li>
        <li>
          The PC program never records your screen, keystrokes, files, microphone, camera or browsing. It acts only on
          commands you send, and a screenshot is taken only when you ask.
        </li>
        <li>MyPC can&apos;t run arbitrary programs: apps are opened from a fixed list and links must be web links.</li>
      </ul>

      <h2>4. Where data is stored, and who processes it</h2>
      <p>
        Data is stored with Supabase (database, sign-in and screenshot storage) in its Mumbai, India region, and the
        website is served by Vercel, which may serve pages from locations outside India. Both act as Data Processors
        under contract and only on our instructions. Google provides sign-in. We don&apos;t share personal data with
        anyone else, except where Indian law requires it.
      </p>

      <h2>5. How data is protected</h2>
      <ul>
        <li>Everything travels over encrypted HTTPS and secure WebSocket connections.</li>
        <li>
          Database access rules let each account read only its own PCs, commands and screenshots. Screenshots are in
          private storage.
        </li>
        <li>
          Each PC has its own random 256-bit access key. The server stores only a fingerprint (hash) of it, and on the
          PC it sits in a folder only Windows administrators can read.
        </li>
        <li>
          Every command sent to a PC is signed. The PC checks the signature and the command&apos;s age, and runs each
          command at most once.
        </li>
        <li>
          If we learn of a personal data breach that affects you, we will tell you and the Data Protection Board of
          India as the DPDP Act requires.
        </li>
      </ul>

      <h2>6. How long we keep data</h2>
      <ul>
        <li>Command history is deleted automatically after 30 days.</li>
        <li>Only the 10 most recent screenshots per PC are kept; older ones are deleted when a new one is taken.</li>
        <li>Removing a PC deletes it, its access key and its command history at once.</li>
        <li>
          <strong>Delete account</strong> at the bottom of the dashboard deletes your account and everything in it (PCs,
          access keys, commands and screenshots) at once.
        </li>
        <li>Hosting providers keep technical logs for a short period under their own policies.</li>
      </ul>

      <h2>7. Your rights</h2>
      <p>Under the DPDP Act you can:</p>
      <ul>
        <li>get a summary of the personal data we process about you and whom it is shared with;</li>
        <li>have inaccurate or incomplete data corrected, and out-of-date data updated;</li>
        <li>have your data erased, which you can do yourself with Delete account, and withdraw consent;</li>
        <li>nominate another person to exercise these rights if you die or become incapable;</li>
        <li>
          have grievances addressed: write to <Contact />. We aim to respond within 7 days and resolve within 30 days.
          If you&apos;re not satisfied, you can complain to the Data Protection Board of India.
        </li>
      </ul>

      <h2>8. Children</h2>
      <p>
        MyPC is meant for people aged 18 and over. Anyone younger may use it only with the verifiable consent of a
        parent or lawful guardian. We don&apos;t knowingly process children&apos;s data otherwise, and we don&apos;t
        track or target children.
      </p>

      <h2>9. Changes</h2>
      <p>
        If this policy changes in a way that matters, we will update the date above and show a notice in the app before
        the change takes effect.
      </p>
    </LegalPage>
  );
}
