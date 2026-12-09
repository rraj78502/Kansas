import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import Link from "next/link";
import SignupForm from "@/components/account/SignupForm";
import { getContent } from "@/lib/content";
import { googleUsableHere, safeNext } from "@/lib/google";
import { studentSignIn } from "../login/actions";
import GoogleButton from "../login/GoogleButton";

export const metadata: Metadata = pageMeta({
  title: "Create a Free Student Account",
  description: "Sign up free with Google or email: keep your visa document checklist on any device and follow your enquiries with Kansas Study Consulting.",
  path: "/account/signup",
});

export default async function StudentSignup({ searchParams }: { searchParams: Promise<{ next?: string }> }) {
  const next = safeNext((await searchParams).next, "/account");
  const [{ features }, usable] = await Promise.all([getContent(), googleUsableHere()]);
  const loginHref = `/account/login${next !== "/account" ? `?next=${encodeURIComponent(next)}` : ""}`;
  return (
    <section className="section account-login">
      <div className="container">
        <div className="login-panel">
          <div>
            <span className="eyebrow">Free student account</span>
            <h1>Create your account</h1>
            <p>It takes a minute and it&apos;s free. You&apos;ll get:</p>
            <ul className="tick-list">
              {features.practice && <li>Interview practice for pre-CAS, UKVI, Australia GS and US F-1, with scored feedback</li>}
              <li>Your document checklist saved to your account</li>
              <li>Updates on the enquiries you send us</li>
              <li>A counsellor who can call you back on your mobile</li>
            </ul>
          </div>
          <div className="login-box">
            <h2>Sign up</h2>
            {usable && (
              <form action={studentSignIn}>
                <input type="hidden" name="next" value={next} />
                <GoogleButton label="Sign up with Google" />
                <p className="small-print">We&apos;ll ask for your mobile number next.</p>
              </form>
            )}
            {features.emailSignup ? (
              <>
                {usable && (
                  <div className="or-divider">
                    <span>or with your email</span>
                  </div>
                )}
                <SignupForm next={next} />
              </>
            ) : (
              !usable && <p className="muted-text">Sign-up opens on our main website soon. In the meantime, contact us and a counsellor will help.</p>
            )}
            <p className="auth-switch">
              Already have an account? <Link href={loginHref}>Sign in</Link>
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
