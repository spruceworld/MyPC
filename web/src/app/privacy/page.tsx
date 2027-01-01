import type { Metadata } from "next";
import { Contact, LegalPage } from "@/components/legal-page";

export const metadata: Metadata = { title: "Privacy policy · MyPC" };

export default function Privacy() {
  return (
    <LegalPage title="Privacy policy" updated="1 January 2027">
      <p>
        MyPC lets you control computers you own from a web browser. This page explains what data the service keeps, why,
        and how to remove it.
      </p>

      <h2>What we collect</h2>
      <ul>
        <li>
          <strong>Your Google account basics:</strong> name, email address and profile picture, received when you sign
          in with Google. We never see your Google password.
        </li>
        <li>
          <strong>Devices you pair:</strong> the name you give each PC, its computer name, Windows version, Windows user
          name, agent version, battery level, memory use, uptime, the list of apps you allowed it to open, and when it
          was last online.
        </li>
        <li>
          <strong>Commands:</strong> each command you send (for example &quot;lock&quot; or &quot;volume 40%&quot;),
          including any link or message text you type, and whether it succeeded.
        </li>
        <li>
          <strong>Screenshots:</strong> only when you press &quot;Take screenshot&quot;. We keep the ten most recent per
          device; older ones are deleted automatically.
        </li>
      </ul>

      <h2>What we don&apos;t do</h2>
      <ul>
        <li>We don&apos;t sell or rent your data, show ads, or use it to train models.</li>
        <li>
          The PC agent doesn&apos;t record your screen, keystrokes, files or browsing. It acts only on commands you
          send.
        </li>
        <li>Google account data is used only to sign you in and show who is signed in.</li>
      </ul>

      <h2>Where data is stored</h2>
      <p>
        Data is stored with Supabase (database, sign-in and file storage) and the website is hosted on Vercel. Both
        process data on our behalf. Access is restricted so that each account can only read its own devices, commands
        and screenshots.
      </p>

      <h2>How long we keep it</h2>
      <ul>
        <li>Removing a device from the dashboard deletes it, its commands and its access key immediately.</li>
        <li>Screenshots beyond the ten most recent per device are deleted when a new one is taken.</li>
        <li>
          To delete your whole account and everything in it, contact <Contact />. We will delete it within 30 days.
        </li>
      </ul>

      <h2>Google user data</h2>
      <p>
        MyPC&apos;s use of information received from Google APIs adheres to the Google API Services User Data Policy,
        including the Limited Use requirements. We request only your basic profile and email address.
      </p>

      <h2>Contact</h2>
      <p>
        Questions or requests: <Contact />.
      </p>
    </LegalPage>
  );
}
