import type { Metadata } from "next";
import Unsubscribe from "./Unsubscribe";

export const metadata: Metadata = {
  title: "Unsubscribe · Kansas",
  robots: { index: false, follow: false },
};

export default async function UnsubscribePage({ params }: { params: Promise<{ token: string }> }) {
  const { token } = await params;
  return (
    <main className="ci-main">
      <Unsubscribe token={token} />
    </main>
  );
}
