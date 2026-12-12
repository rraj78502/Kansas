import "server-only";
import { headers } from "next/headers";
import { googleEnabled } from "@/auth";

/** Google only sends people back to the registered address (AUTH_URL), so offer
 *  Google sign-in only when the site is opened there. */
export async function googleUsableHere() {
  if (!googleEnabled) return false;
  const authUrl = process.env.AUTH_URL;
  if (!authUrl) return true;
  const h = await headers();
  const host = (h.get("x-forwarded-host") ?? h.get("host") ?? "").split(",")[0].trim().toLowerCase();
  return host === new URL(authUrl).host.toLowerCase();
}

/** Where Google sign-in should send someone afterwards: only our own pages. */
export function safeNext(next: string | null | undefined, fallback: string) {
  return next && /^\/(account|tools|counsellor|guides|ielts)(\/|$|\?)/.test(next) && !next.startsWith("//") ? next : fallback;
}
