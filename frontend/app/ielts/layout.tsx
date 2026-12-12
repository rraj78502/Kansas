import type { Metadata } from "next";
import CookieConsent from "@/components/CookieConsent";
import VisitTracker from "@/components/VisitTracker";
import IeltsShell from "@/components/ielts/IeltsShell";
import "./ielts.css";

export const metadata: Metadata = {
  title: { default: "Free IELTS Practice Tests", template: "%s | Kansas IELTS Practice" },
  description:
    "Free IELTS Academic and General Training practice: full listening, reading, writing and speaking tests with instant marking, guided answers and AI feedback on writing and speaking.",
  // For signed-in students only, so not for search engines.
  robots: { index: false, follow: false },
};

export default function IeltsLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <IeltsShell>{children}</IeltsShell>
      <CookieConsent />
      <VisitTracker />
    </>
  );
}
