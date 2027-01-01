// Public values are inlined at build time; keep the literal process.env access.
export const SUPABASE_URL = process.env.NEXT_PUBLIC_SUPABASE_URL ?? "";
export const SUPABASE_PUBLISHABLE_KEY = process.env.NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY ?? "";

export const AGENT_DOWNLOAD_URL =
  process.env.NEXT_PUBLIC_AGENT_DOWNLOAD_URL ||
  (SUPABASE_URL ? `${SUPABASE_URL}/storage/v1/object/public/downloads/mypc-agent.exe` : "");

export function assertSupabaseEnv() {
  if (!SUPABASE_URL || !SUPABASE_PUBLISHABLE_KEY) {
    throw new Error(
      "Missing NEXT_PUBLIC_SUPABASE_URL or NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY. Copy web/.env.example to web/.env.local.",
    );
  }
}
