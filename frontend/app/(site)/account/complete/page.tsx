import type { Metadata } from "next";
import { Suspense } from "react";
import { CompleteProfile } from "@/components/account/AuthSteps";

export const metadata: Metadata = { title: "One last step", robots: { index: false }, alternates: { canonical: "/account/complete" } };

export default function Page() {
  return (
    <section className="section account-login">
      <div className="container">
        <div className="login-box auth-single">
          <h1>One last step</h1>
          <Suspense>
            <CompleteProfile />
          </Suspense>
        </div>
      </div>
    </section>
  );
}
