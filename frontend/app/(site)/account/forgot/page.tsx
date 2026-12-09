import type { Metadata } from "next";
import { Suspense } from "react";
import { ForgotPassword } from "@/components/account/AuthSteps";

export const metadata: Metadata = { title: "Forgot your password?", robots: { index: false }, alternates: { canonical: "/account/forgot" } };

export default function Page() {
  return (
    <section className="section account-login">
      <div className="container">
        <div className="login-box auth-single">
          <h1>Forgot your password?</h1>
          <Suspense>
            <ForgotPassword />
          </Suspense>
        </div>
      </div>
    </section>
  );
}
