import type { Metadata } from "next";
import QuoteClient from "./QuoteClient";

// A private quote link. It loads in the browser (never cached or indexed),
// so each visitor's own requests are counted and rate-limited.
export const metadata: Metadata = {
  title: "Your cost estimate",
  robots: { index: false, follow: false, nocache: true },
  referrer: "no-referrer",
};

export default async function QuotePage({ params }: { params: Promise<{ token: string }> }) {
  const { token } = await params;
  return (
    <section className="section qv-section">
      <div className="container">
        <QuoteClient token={token} />
      </div>
    </section>
  );
}
