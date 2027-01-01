import type { Metadata } from "next";
import { Contact, LegalPage } from "@/components/legal-page";

export const metadata: Metadata = { title: "Terms of service · MyPC" };

export default function Terms() {
  return (
    <LegalPage title="Terms of service" updated="1 January 2027">
      <p>By signing in to MyPC you agree to these terms.</p>

      <h2>Use it on your own computers</h2>
      <p>
        Only pair computers that you own or are allowed to control. Don&apos;t use MyPC to access, monitor or disrupt
        anyone else&apos;s computer.
      </p>

      <h2>Your account</h2>
      <p>
        Keep your Google account secure: anyone who can sign in to it can control your paired PCs. If you think it has
        been compromised, remove your devices from the dashboard and secure your Google account.
      </p>

      <h2>The service is provided as is</h2>
      <p>
        MyPC is provided free of charge and without warranty. Commands can fail or be delayed (for example when a PC is
        asleep, off or offline), and power commands like shut down close programs, which can lose unsaved work. We are
        not liable for lost data, downtime or other damage arising from use of the service.
      </p>

      <h2>Changes and ending</h2>
      <p>
        We may change or stop the service, or suspend accounts that misuse it. You can stop at any time by removing
        your devices, which also uninstalls the agent.
      </p>

      <h2>Contact</h2>
      <p>
        <Contact />
      </p>
    </LegalPage>
  );
}
