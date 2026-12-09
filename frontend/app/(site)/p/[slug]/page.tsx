import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import { notFound } from "next/navigation";
import CtaBand from "@/components/CtaBand";
import PageHero from "@/components/PageHero";
import RichText from "@/components/RichText";
import { getPage } from "@/lib/content";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const page = await getPage((await params).slug);
  if (!page) return {};
  const text = page.body
    .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1")
    .replace(/[#*\-]/g, "")
    .replace(/\s+/g, " ")
    .trim();
  const description = text.length > 155 ? text.slice(0, text.lastIndexOf(" ", 152)) + "…" : text;
  return pageMeta({ title: page.title, description: description || `${page.title} | Kansas Study Consulting`, path: `/p/${page.slug}` });
}

export default async function ContentPage({ params }: Props) {
  const page = await getPage((await params).slug);
  if (!page) notFound();
  return (
    <>
      <PageHero path={`/p/${page.slug}`} title={page.title} crumb={page.title} />
      <section className="section">
        <div className="container" style={{ maxWidth: 820 }}>
          <RichText text={page.body} />
        </div>
      </section>
      <CtaBand />
    </>
  );
}
