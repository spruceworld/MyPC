import { NextResponse } from "next/server";
import { setupDownloadUrl } from "@/lib/download";

export async function GET() {
  const url = setupDownloadUrl();
  if (!url) return NextResponse.json({ error: "download not configured" }, { status: 404 });
  return NextResponse.redirect(url, 302);
}
