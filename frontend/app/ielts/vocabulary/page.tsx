import type { Metadata } from "next";
import { IeltsFooter } from "@/components/ielts/IeltsShell";
import Vocabulary from "@/components/ielts/Vocabulary";

export const metadata: Metadata = {
  title: "IELTS Vocabulary",
  description: "Look up words, see them in IELTS-style reading passages, and keep your own starred list.",
  alternates: { canonical: "/ielts/vocabulary" },
};

export default function Page() {
  return (
    <>
      <Vocabulary />
      <IeltsFooter />
    </>
  );
}
