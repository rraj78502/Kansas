import type { Metadata } from "next";
import Link from "next/link";
import Icon from "@/components/Icon";
import { getContent } from "@/lib/content";
import { googleUsableHere, safeNext } from "@/lib/google";
import { studentSignIn } from "./actions";
import GoogleButton from "./GoogleButton";

export const metadata: Metadata = { title: "Student sign in", robots: { index: false } };

const errors: Record<string, string> = {
  mismatch: "That email is already linked to a different Google account. Sign in with that account.",
  AccessDenied: "Google couldn't confirm that account's email address.",
};

export default async function StudentLogin({ searchParams }: { searchParams: Promise<{ error?: string; next?: string }> }) {
  const { error, next } = await searchParams;
  const [{ settings, features }, usable] = await Promise.all([getContent(), googleUsableHere()]);
  const message = error ? (errors[error] ?? "Sign-in didn't work. Please try again.") : "";
  const authUrl = process.env.AUTH_URL ? new URL(process.env.AUTH_URL).origin : "";
  return (
    <section className="section account-login">
      <div className="container">
        <div className="login-panel">
          <div>
            <span className="eyebrow">Student portal</span>
            <h1>Your study-abroad toolkit</h1>
            <p>Sign in with Google to keep everything in one place:</p>
            <ul className="tick-list">
              {features.practice && <li>Practise pre-CAS, UKVI, Australia GS and US F-1 interviews with scored feedback</li>}
              {features.practice && <li>Track your progress and see what to work on next</li>}
              <li>Keep your document checklist with you on any device</li>
              <li>See the enquiries you&apos;ve sent to {settings.company.shortName}</li>
            </ul>
          </div>
          <div className="login-box">
            <h2>Sign in</h2>
            {message && (
              <p className="form-error" role="alert">
                {message}
              </p>
            )}
            {usable ? (
              <form action={studentSignIn}>
                <input type="hidden" name="next" value={safeNext(next, "/account")} />
                <GoogleButton />
              </form>
            ) : (
              <p className="muted-text">
                Student sign-in works on our main website
                {authUrl && (
                  <>
                    : <a href={`${authUrl}/account/login`}>{authUrl.replace(/^https?:\/\//, "")}</a>
                  </>
                )}
                . It isn&apos;t available at this address.
              </p>
            )}
            <p className="small-print">
              We only use your name, email and profile photo from Google. You can delete your account at any time.
            </p>
            <p className="small-print">
              <Icon name="check" size={14} /> No sign-up needed for the <Link href="/tools/funding-calculator">funding calculator</Link>
              {features.chat ? ", " : " or "}
              <Link href="/tools/document-checklist">checklist</Link>
              {features.chat && (
                <>
                  {" "}
                  or <Link href="/counsellor">AI assistant</Link>
                </>
              )}
              .
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
