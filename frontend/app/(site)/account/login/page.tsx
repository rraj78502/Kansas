import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import Link from "next/link";
import PasswordLoginForm from "@/components/account/PasswordLoginForm";
import { getContent } from "@/lib/content";
import { googleUsableHere, safeNext } from "@/lib/google";
import { studentSignIn } from "./actions";
import GoogleButton from "./GoogleButton";

export const metadata: Metadata = pageMeta({
  title: "Student Sign In",
  description: "Sign in to your free Kansas Study Consulting student account.",
  path: "/account/login",
  noindex: true,
});

const errors: Record<string, string> = {
  mismatch: "That email is already linked to a different Google account. Sign in with that account.",
  AccessDenied: "Google couldn't confirm that account's email address.",
};

export default async function StudentLogin({ searchParams }: { searchParams: Promise<{ error?: string; next?: string }> }) {
  const { error, next: rawNext } = await searchParams;
  const next = safeNext(rawNext, "/account");
  const [{ settings, features }, usable] = await Promise.all([getContent(), googleUsableHere()]);
  const message = error ? (errors[error] ?? "Sign-in didn't work. Please try again.") : "";
  const authUrl = process.env.AUTH_URL ? new URL(process.env.AUTH_URL).origin : "";
  const signupHref = `/account/signup${next !== "/account" ? `?next=${encodeURIComponent(next)}` : ""}`;
  return (
    <section className="section account-login">
      <div className="container">
        <div className="login-panel">
          {next.startsWith("/ielts") ? (
            <div>
              <span className="eyebrow">Free IELTS practice</span>
              <h1>Sign in to start your IELTS test</h1>
              <p>Practise with full-length IELTS tests, free with your {settings.company.shortName} account:</p>
              <ul className="tick-list">
                <li>Listening, Reading, Writing and Speaking, timed like the real exam</li>
                <li>Instant band scores for Listening and Reading, with explanations</li>
                <li>Feedback on your Writing and Speaking</li>
                <li>Your scores saved, so you can see your progress</li>
              </ul>
              <p className="muted-text" style={{ marginTop: "1rem" }}>New here? Creating an account takes a minute and is free.</p>
            </div>
          ) : (
            <div>
              <span className="eyebrow">Student portal</span>
              <h1>Your study-abroad toolkit</h1>
              <p>Sign in to keep everything in one place:</p>
              <ul className="tick-list">
                {features.practice && <li>Practise pre-CAS, UKVI, Australia GS and US F-1 interviews with scored feedback</li>}
                {features.practice && <li>Track your progress and see what to work on next</li>}
                <li>Free IELTS practice tests with band scores</li>
                <li>Keep your document checklist with you on any device</li>
                <li>See the enquiries you&apos;ve sent to {settings.company.shortName}</li>
              </ul>
            </div>
          )}
          <div className="login-box">
            <h2>Sign in</h2>
            {message && (
              <p className="form-error" role="alert">
                {message}
              </p>
            )}
            {usable ? (
              <form action={studentSignIn}>
                <input type="hidden" name="next" value={next} />
                <GoogleButton />
              </form>
            ) : (
              <p className="muted-text">
                Google sign-in works on our main website
                {authUrl && (
                  <>
                    : <a href={`${authUrl}/account/login`}>{authUrl.replace(/^https?:\/\//, "")}</a>
                  </>
                )}
                .
              </p>
            )}
            {/* Shown even when email sign-up is off: an admin can set a password for a student. */}
            <div className="or-divider">
              <span>or with your email</span>
            </div>
            <PasswordLoginForm next={next} canReset={features.emailSignup} />
            <p className="auth-switch">
              New here? <Link href={signupHref}>Create an account</Link>
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
