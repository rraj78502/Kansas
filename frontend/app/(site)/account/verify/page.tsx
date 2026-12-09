import type { Metadata } from "next";
import { Suspense } from "react";
import { VerifyEmail } from "@/components/account/AuthSteps";

export const metadata: Metadata = { title: "Confirming your email", robots: { index: false }, alternates: { canonical: "/account/verify" } };

export default function Page() {
  return (
    <section className="section account-login">
      <div className="container">
        <div className="login-box auth-single">
          <h1>Confirming your email</h1>
          <Suspense>
            <VerifyEmail />
          </Suspense>
        </div>
      </div>
    </section>
  );
}
