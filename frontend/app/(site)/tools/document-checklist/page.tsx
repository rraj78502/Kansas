import type { Metadata } from "next";
import CtaBand from "@/components/CtaBand";
import DocumentChecklist from "@/components/DocumentChecklist";
import PageHero from "@/components/PageHero";

export const metadata: Metadata = {
  title: "Student visa document checklist",
  description: "Tick off every document you need for a UK or Australian student visa. Free, saved on your device or in your account.",
  alternates: { canonical: "/tools/document-checklist" },
};

export default function Page() {
  return (
    <>
      <PageHero title="Document checklist" crumb="Document checklist" lead="Everything you need for your student visa, step by step. Tick items off as you collect them." />
      <section className="section">
        <div className="container" style={{ maxWidth: 860 }}>
          <DocumentChecklist />
        </div>
      </section>
      <CtaBand />
    </>
  );
}
