import type { Metadata } from "next";
import Library from "@/components/ielts/Library";
import { getLibrary } from "@/lib/ielts-server";

export const metadata: Metadata = {
  title: "IELTS Academic Practice Tests",
  description: "Free full IELTS Academic practice tests: listening, reading, writing and speaking, with instant marking and band scores.",
  alternates: { canonical: "/ielts/practice" },
};

export default async function Page() {
  return <Library kind="academic" books={await getLibrary()} />;
}
