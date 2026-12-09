import { headers } from "next/headers";
import { googleEnabled } from "@/auth";

// Google only sends people back to the registered address (AUTH_URL), so offer
// the button only when the panel is opened there.
async function googleUsableHere() {
  if (!googleEnabled) return false;
  const authUrl = process.env.AUTH_URL;
  if (!authUrl) return true;
  const h = await headers();
  const host = (h.get("x-forwarded-host") ?? h.get("host") ?? "").split(",")[0].trim().toLowerCase();
  return host === new URL(authUrl).host.toLowerCase();
}
import LoginForm from "./LoginForm";

const errors: Record<string, string> = {
  "not-admin": "That Google account isn't an admin. Ask an existing admin to add your email under Admin users.",
  mismatch: "This admin account is linked to a different Google account. Sign in with that account or use your password.",
  AccessDenied: "Google couldn't confirm that account's email address.",
};

export default async function LoginPage({ searchParams }: { searchParams: Promise<{ error?: string }> }) {
  const { error } = await searchParams;
  const message = error ? (errors[error] ?? "Google sign-in didn't work. Please try again, or sign in with your password.") : "";
  return <LoginForm googleEnabled={await googleUsableHere()} initialError={message} />;
}
