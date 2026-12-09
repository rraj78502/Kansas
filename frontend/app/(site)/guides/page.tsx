import type { Metadata } from "next";
import CtaBand from "@/components/CtaBand";
import GuideList from "@/components/GuideList";
import PageHero from "@/components/PageHero";
import { getContent } from "@/lib/content";

export const metadata: Metadata = {
  title: "Study abroad guides",
  description: "Clear guides on student visas, money, English tests and interviews, each with the official sources we checked and the date we checked them.",
  alternates: { canonical: "/guides" },
};

export default async function GuidesPage() {
  const { guides, guideTopics } = await getContent();
  return (
    <>
      <PageHero title="Guides" crumb="Guides" lead="Every guide shows the official sources we used and when we last checked them." />
      <section className="section">
        <div className="container">
          {guides.length === 0 ? <p className="muted-text">Guides are on their way. In the meantime, ask a counsellor.</p> : <GuideList guides={guides} topics={guideTopics} />}
        </div>
      </section>
      <CtaBand />
    </>
  );
}
