import type { Metadata } from "next";
import RelatedLinks from "@/components/RelatedLinks";
import { pageMeta } from "@/lib/seo";
import CtaBand from "@/components/CtaBand";
import DocumentChecklist from "@/components/DocumentChecklist";
import PageHero from "@/components/PageHero";

export const metadata: Metadata = pageMeta({
  title: "Student Visa Document Checklist (UK & Australia)",
  description: "Tick off every document you need for a UK or Australian student visa, from offer letter to travel. Free, saved on your device or in your account.",
  path: "/tools/document-checklist",
});

export default function Page() {
  return (
    <>
      <PageHero path="/tools/document-checklist" parent={{ name: "Tools", href: "/tools" }} title="Student visa document checklist" crumb="Document checklist" lead="Everything you need for your student visa, step by step. Tick items off as you collect them." />
      <section className="section">
        <div className="container" style={{ maxWidth: 860 }}>
          <DocumentChecklist />
        </div>
      </section>
      <CtaBand />
      <RelatedLinks current="/tools/document-checklist" />
    </>
  );
}
