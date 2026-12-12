import type { Metadata } from "next";
import Link from "next/link";
import CtaBand from "@/components/CtaBand";
import JsonLd from "@/components/JsonLd";
import PageHero from "@/components/PageHero";
import ShareButtons from "@/components/ShareButtons";
import Testimonials from "@/components/Testimonials";
import { getContent } from "@/lib/content";
import { pageMeta, reviewsGraph } from "@/lib/seo";
import { siteUrl } from "@/lib/site";

export const metadata: Metadata = pageMeta({
  title: "Student Success Stories: Visas Granted",
  description: "Meet Kansas Study Consulting students from Nepal who got their visas and are now studying in the UK, USA, Australia and Canada.",
  path: "/success-stories",
});

export default async function SuccessStoriesPage() {
  const { students } = await getContent();
  return (
    <>
      <PageHero
        path="/success-stories"
        title="Student Success Stories"
        crumb="Success stories"
        lead="Real Kansas students who received their visas and are now studying abroad."
      />
      <section className="section">
        <div className="container">
          <ShareButtons url={`${siteUrl}/success-stories`} title="Kansas Study Consulting student success stories" />
          {students.length ? (
            <Testimonials students={students} />
          ) : (
            <p className="muted-text">Success stories are coming soon.</p>
          )}
          <p className="section-note">
            Could you be next? <Link href="/visa-check">Take the free visa check</Link> or <Link href="/contact">book free counselling</Link>.
          </p>
          <JsonLd data={reviewsGraph(students)} />
        </div>
      </section>
      <CtaBand />
    </>
  );
}
