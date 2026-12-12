import type { Metadata } from "next";
import IeltsHome from "@/components/ielts/IeltsHome";

export const metadata: Metadata = {
  title: { absolute: "IELTS Practice | Kansas Study Consulting" },
};

export default function Page() {
  return <IeltsHome />;
}
