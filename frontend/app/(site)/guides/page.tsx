import type { Metadata } from "next";
import RelatedLinks from "@/components/RelatedLinks";
import { pageMeta } from "@/lib/seo";
import CtaBand from "@/components/CtaBand";
import GuideList from "@/components/GuideList";
import PageHero from "@/components/PageHero";
import { getContent } from "@/lib/content";

export const metadata: Metadata = pageMeta({
  title: "Study Abroad Guides for Nepali Students",
  description: "Clear guides on student visas, money, English tests and interviews, each with the official sources we checked and the date we checked them.",
  path: "/guides",
});

export default async function GuidesPage() {
  const { guides, guideTopics } = await getContent();
  return (
    <>
      <PageHero path="/guides" title="Study abroad guides" crumb="Guides" lead="Every guide shows the official sources we used and when we last checked them." />
      <section className="section">
        <div className="container">
          {guides.length === 0 ? <p className="muted-text">Guides are on their way. In the meantime, ask a counsellor.</p> : <GuideList guides={guides} topics={guideTopics} />}
        </div>
      </section>
      <CtaBand />
      <RelatedLinks current="/guides" />
    </>
  );
}
