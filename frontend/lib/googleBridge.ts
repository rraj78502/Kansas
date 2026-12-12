import "server-only";
import { auth } from "@/auth";

const backendUrl = process.env.BACKEND_URL ?? "http://localhost:8080";

/** After NextAuth's Google sign-in, ask the Go API to start a session
 *  (admin or student) and pass its cookie on. NextAuth's own cookies are dropped. */
export async function bridgeGoogleSession(
  req: Request,
  endpoint: "google-session" | "student-session",
  onSuccess: string | ((body: Record<string, unknown>) => string),
  onError: (reason: string) => string,
): Promise<Response> {
  const session = (await auth()) as {
    user?: { email?: string | null; name?: string | null; image?: string | null };
    googleSub?: string;
    emailVerified?: boolean;
  } | null;
  const headers = new Headers({ "Cache-Control": "no-store" });
  for (const part of (req.headers.get("cookie") ?? "").split(";")) {
    const name = part.split("=")[0].trim();
    if (/^(__Secure-|__Host-)?authjs\./.test(name)) {
      headers.append("Set-Cookie", `${name}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax${name.startsWith("__") ? "; Secure" : ""}`);
    }
  }
  const redirect = (to: string) => {
    headers.set("Location", to);
    return new Response(null, { status: 303, headers });
  };
  const email = session?.user?.email;
  if (!email || !session?.googleSub) return redirect(onError("google"));
  const xff = req.headers.get("x-forwarded-for") ?? "";
  let res: Response;
  try {
    res = await fetch(`${backendUrl}/api/internal/${endpoint}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Internal-Secret": process.env.INTERNAL_API_SECRET ?? "" },
      body: JSON.stringify({
        email,
        emailVerified: session.emailVerified === true,
        sub: session.googleSub,
        ip: xff.split(",").pop()?.trim() ?? "",
        ...(endpoint === "student-session" ? { name: session.user?.name ?? "", picture: session.user?.image ?? "" } : {}),
      }),
      cache: "no-store",
      signal: AbortSignal.timeout(10000),
    });
  } catch {
    return redirect(onError("google"));
  }
  if (res.status === 403) {
    const body = (await res.json().catch(() => ({}))) as { reason?: string };
    return redirect(onError(body.reason === "mismatch" ? "mismatch" : body.reason === "unverified" ? "AccessDenied" : "not-admin"));
  }
  if (!res.ok) return redirect(onError("google"));
  for (const c of res.headers.getSetCookie()) headers.append("Set-Cookie", c);
  if (typeof onSuccess === "string") return redirect(onSuccess);
  return redirect(onSuccess((await res.json().catch(() => ({}))) as Record<string, unknown>));
}
