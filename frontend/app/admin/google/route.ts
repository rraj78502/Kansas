import { bridgeGoogleSession } from "@/lib/googleBridge";

// Turns a verified Google sign-in into an admin session from the Go API.
export function GET(req: Request) {
  return bridgeGoogleSession(req, "google-session", "/admin", (reason) => `/admin/login?error=${reason}`);
}
