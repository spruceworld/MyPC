import { AGENT_DOWNLOAD_URL } from "./env";

/** Link to the Windows installer, saved as MyPC-Setup.exe. */
export function setupDownloadUrl(): string {
  if (!AGENT_DOWNLOAD_URL) return "";
  const u = new URL(AGENT_DOWNLOAD_URL);
  if (u.pathname.includes("/storage/v1/object/")) {
    u.searchParams.set("download", "MyPC-Setup.exe"); // Supabase Storage names the file from this
  }
  return u.toString();
}
