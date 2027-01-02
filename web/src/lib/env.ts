// Public values are inlined at build time; keep the literal process.env access.
// Pasted values often carry spaces, quotes, a trailing slash or "/rest/v1";
// any of these breaks sign-in, so clean them up.
export const SUPABASE_URL = (process.env.NEXT_PUBLIC_SUPABASE_URL ?? "")
  .trim()
  .replace(/^["']|["']$/g, "")
  .replace(/\/(rest|auth)\/v1\/?$/, "")
  .replace(/\/+$/, "");
export const SUPABASE_PUBLISHABLE_KEY = (process.env.NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY ?? "")
  .trim()
  .replace(/^["']|["']$/g, "");

// The installer is published by the "Windows installer" workflow as the latest
// GitHub Release of this repository.
export const AGENT_DOWNLOAD_URL =
  process.env.NEXT_PUBLIC_AGENT_DOWNLOAD_URL ||
  "https://github.com/spruceworld/MyPC/releases/latest/download/MyPC-Setup.exe";

export function assertSupabaseEnv() {
  if (!SUPABASE_URL || !SUPABASE_PUBLISHABLE_KEY) {
    throw new Error(
      "Missing NEXT_PUBLIC_SUPABASE_URL or NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY. Copy web/.env.example to web/.env.local.",
    );
  }
}

// Microsoft Store product ID (Partner Center > Product identity, e.g. 9NXXXXXXXXXX).
// When set, pairing offers "Get it from Microsoft", which installs without warnings.
export const MS_STORE_ID = process.env.NEXT_PUBLIC_MS_STORE_ID ?? "";
