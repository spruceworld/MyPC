import { NextResponse, type NextRequest } from "next/server";
import { setupDownloadUrl } from "@/lib/download";

// Short link shown on the phone: type it on the PC to get setup with the
// pairing code already inside the file name. The code is only checked when
// setup redeems it.
export async function GET(_req: NextRequest, ctx: RouteContext<"/get/[code]">) {
  const { code } = await ctx.params;
  const clean = code.toUpperCase().replace(/[^A-Z0-9]/g, "");
  const url = setupDownloadUrl(clean.length === 8 ? clean : undefined);
  if (!url) return NextResponse.json({ error: "download not configured" }, { status: 404 });
  return NextResponse.redirect(url, 302);
}
