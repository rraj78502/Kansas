import { auth } from "@/auth";

const backendUrl = process.env.BACKEND_URL ?? "http://localhost:8080";

// Turns a verified Google sign-in into an admin session from the Go API.
export async function GET(req: Request) {
  const session = (await auth()) as { user?: { email?: string | null }; googleSub?: string; emailVerified?: boolean } | null;
  const headers = new Headers({ "Cache-Control": "no-store" });

  // The NextAuth cookies have done their job; drop them either way.
  const cookieHeader = req.headers.get("cookie") ?? "";
  for (const part of cookieHeader.split(";")) {
    const name = part.split("=")[0].trim();
    if (/^(__Secure-|__Host-)?authjs\./.test(name)) {
      const secure = name.startsWith("__") ? "; Secure" : "";
      headers.append("Set-Cookie", `${name}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax${secure}`);
    }
  }
  const redirect = (to: string) => {
    headers.set("Location", to);
    return new Response(null, { status: 303, headers });
  };

  const email = session?.user?.email;
  if (!email || !session?.googleSub) return redirect("/admin/login?error=google");

  const xff = req.headers.get("x-forwarded-for") ?? "";
  let res: Response;
  try {
    res = await fetch(`${backendUrl}/api/internal/google-session`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Internal-Secret": process.env.INTERNAL_API_SECRET ?? "" },
      body: JSON.stringify({ email, emailVerified: session.emailVerified === true, sub: session.googleSub, ip: xff.split(",").pop()?.trim() ?? "" }),
      cache: "no-store",
      signal: AbortSignal.timeout(10000),
    });
  } catch {
    return redirect("/admin/login?error=google");
  }
  if (res.status === 403) {
    const body = (await res.json().catch(() => ({}))) as { reason?: string };
    return redirect(`/admin/login?error=${body.reason === "mismatch" ? "mismatch" : body.reason === "unverified" ? "AccessDenied" : "not-admin"}`);
  }
  if (!res.ok) return redirect("/admin/login?error=google");
  for (const c of res.headers.getSetCookie()) headers.append("Set-Cookie", c);
  return redirect("/admin");
}
