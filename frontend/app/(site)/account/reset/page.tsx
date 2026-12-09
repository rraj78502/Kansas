import type { Metadata } from "next";
import { Suspense } from "react";
import { ResetPassword } from "@/components/account/AuthSteps";

export const metadata: Metadata = { title: "Choose a new password", robots: { index: false }, alternates: { canonical: "/account/reset" } };

export default function Page() {
  return (
    <section className="section account-login">
      <div className="container">
        <div className="login-box auth-single">
          <h1>Choose a new password</h1>
          <Suspense>
            <ResetPassword />
          </Suspense>
        </div>
      </div>
    </section>
  );
}
