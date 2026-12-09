import type { Metadata } from "next";
import AccountNav from "@/components/account/AccountNav";
import AccountProvider from "@/components/account/AccountProvider";

export const metadata: Metadata = { title: "My account", robots: { index: false } };

export default function AccountLayout({ children }: { children: React.ReactNode }) {
  return (
    <AccountProvider>
      <AccountNav />
      <section className="section account-main">
        <div className="container">{children}</div>
      </section>
    </AccountProvider>
  );
}
