import type { Metadata } from "next";
import CheckIn from "./CheckIn";

export const metadata: Metadata = {
  title: "Check in · Kansas",
  robots: { index: false, follow: false },
};

export default async function CheckInPage({ params }: { params: Promise<{ key: string }> }) {
  const { key } = await params;
  return (
    <main className="ci-main">
      <CheckIn officeKey={key} />
    </main>
  );
}
