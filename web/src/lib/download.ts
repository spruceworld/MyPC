import { AGENT_DOWNLOAD_URL } from "./env";

/**
 * Link to the Windows setup file. With a pairing code, the file is saved as
 * MyPC-Setup-<code>.exe and setup connects without typing anything.
 */
export function setupDownloadUrl(code?: string): string {
  if (!AGENT_DOWNLOAD_URL) return "";
  const name = code ? `MyPC-Setup-${code}.exe` : "MyPC-Setup.exe";
  const u = new URL(AGENT_DOWNLOAD_URL);
  u.searchParams.set("download", name); // Supabase Storage sets Content-Disposition from this
  return u.toString();
}
