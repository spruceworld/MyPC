import { NextResponse } from "next/server";
import { SUPABASE_PUBLISHABLE_KEY, SUPABASE_URL } from "@/lib/env";

// The agent asks which Supabase project this site uses when it pairs, so the
// server can move (for example to a nearer region) without a new agent build.
// Both values are public: they already ship in this site's JavaScript.
export function GET() {
  if (!SUPABASE_URL || !SUPABASE_PUBLISHABLE_KEY) {
    return NextResponse.json({ error: "not configured" }, { status: 503 });
  }
  return NextResponse.json(
    { supabase_url: SUPABASE_URL.replace(/\/+$/, ""), supabase_key: SUPABASE_PUBLISHABLE_KEY },
    { headers: { "Cache-Control": "public, max-age=60" } },
  );
}
