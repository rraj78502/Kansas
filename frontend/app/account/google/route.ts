import { bridgeGoogleSession } from "@/lib/googleBridge";
import { safeNext } from "@/lib/google";

// Turns a verified Google sign-in into a student portal session.
export function GET(req: Request) {
  const next = safeNext(new URL(req.url).searchParams.get("next"), "/account");
  return bridgeGoogleSession(
    req,
    "student-session",
    // New Google sign-ups add their mobile number first.
    (body) => ((body.student as { phone?: string } | undefined)?.phone ? next : `/account/complete?next=${encodeURIComponent(next)}`),
    (reason) => `/account/login?error=${reason}&next=${encodeURIComponent(next)}`,
  );
}
