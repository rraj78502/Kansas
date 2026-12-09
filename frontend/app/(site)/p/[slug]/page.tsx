import type { Metadata } from "next";
import { notFound } from "next/navigation";
import CtaBand from "@/components/CtaBand";
import PageHero from "@/components/PageHero";
import RichText from "@/components/RichText";
import { getPage } from "@/lib/content";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const page = await getPage((await params).slug);
  if (!page) return {};
  const text = page.body.replace(/[#*\-]/g, "").replace(/\s+/g, " ").trim();
  return {
    title: page.title,
    description: text.slice(0, 155),
    alternates: { canonical: `/p/${page.slug}` },
  };
}

export default async function ContentPage({ params }: Props) {
  const page = await getPage((await params).slug);
  if (!page) notFound();
  return (
    <>
      <PageHero title={page.title} crumb={page.title} />
      <section className="section">
        <div className="container" style={{ maxWidth: 820 }}>
          <RichText text={page.body} />
        </div>
      </section>
      <CtaBand />
    </>
  );
}
