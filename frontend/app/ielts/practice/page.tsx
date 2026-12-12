import type { Metadata } from "next";
import Library from "@/components/ielts/Library";

export const metadata: Metadata = {
  title: "IELTS Academic Practice Tests",
  description: "Free full IELTS Academic practice tests: listening, reading, writing and speaking, with instant marking and band scores.",
};

export default function Page() {
  return <Library kind="academic" />;
}
