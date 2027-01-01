import { createHash } from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";
import { createSupabaseAdmin } from "@/lib/supabase/admin";

const MAX_BYTES = 4 * 1024 * 1024; // Vercel functions accept up to 4.5 MB bodies.
const KEEP_PER_DEVICE = 10;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * The PC agent posts a JPEG here in answer to a "screenshot" command.
 * Auth: "Authorization: Bearer <device token>" plus the command id it is answering.
 * The file lands in the private "screenshots" bucket, which only the owner can read.
 */
export async function POST(request: NextRequest) {
  const token = request.headers.get("authorization")?.replace(/^Bearer\s+/i, "") ?? "";
  const commandId = request.headers.get("x-command-id") ?? "";
  if (token.length < 32 || !UUID.test(commandId)) {
    return NextResponse.json({ error: "bad request" }, { status: 400 });
  }
  if (!request.headers.get("content-type")?.startsWith("image/jpeg")) {
    return NextResponse.json({ error: "expected image/jpeg" }, { status: 415 });
  }

  const admin = createSupabaseAdmin();
  const tokenHash = createHash("sha256").update(token).digest("hex");

  const { data: tok } = await admin.from("device_tokens").select("device_id").eq("token_hash", tokenHash).maybeSingle();
  if (!tok) return NextResponse.json({ error: "unknown device" }, { status: 401 });

  const { data: cmd } = await admin
    .from("commands")
    .select("id, user_id, device_id, type, status")
    .eq("id", commandId)
    .eq("device_id", tok.device_id)
    .maybeSingle();
  if (!cmd || cmd.type !== "screenshot" || !["pending", "delivered"].includes(cmd.status)) {
    return NextResponse.json({ error: "no such screenshot request" }, { status: 404 });
  }

  const body = await request.arrayBuffer();
  if (body.byteLength === 0 || body.byteLength > MAX_BYTES) {
    return NextResponse.json({ error: "image too large" }, { status: 413 });
  }

  const folder = `${cmd.user_id}/${cmd.device_id}`;
  const path = `${folder}/${cmd.id}.jpg`;
  const bucket = admin.storage.from("screenshots");
  const { error: upErr } = await bucket.upload(path, body, { contentType: "image/jpeg", upsert: true });
  if (upErr) return NextResponse.json({ error: "upload failed" }, { status: 500 });

  await admin
    .from("commands")
    .update({ status: "succeeded", result: { path, bytes: body.byteLength }, completed_at: new Date().toISOString() })
    .eq("id", cmd.id);

  // Keep storage tidy: only the newest few screenshots per device.
  const { data: files } = await bucket.list(folder, { sortBy: { column: "created_at", order: "desc" }, limit: 100 });
  const stale = (files ?? []).slice(KEEP_PER_DEVICE).map((f) => `${folder}/${f.name}`);
  if (stale.length) await bucket.remove(stale);

  return NextResponse.json({ path });
}
