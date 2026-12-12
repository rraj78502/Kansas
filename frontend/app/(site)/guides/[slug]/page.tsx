import type { Metadata } from "next";
import RelatedLinks from "@/components/RelatedLinks";
import JsonLd from "@/components/JsonLd";
import { breadcrumbGraph, ogImage, orgId, pageMeta } from "@/lib/seo";
import { siteUrl } from "@/lib/site";
import Link from "next/link";
import { notFound } from "next/navigation";
import CtaBand from "@/components/CtaBand";
import Icon from "@/components/Icon";
import RichText from "@/components/RichText";
import { getGuide } from "@/lib/content";

type Props = { params: Promise<{ slug: string }> };
const day = (iso: string) => new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", year: "numeric" }).format(new Date(iso.length === 10 ? iso + "T00:00:00" : iso));

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const g = await getGuide((await params).slug);
  if (!g) return {};
  return pageMeta({
    title: g.guide.title,
    description: g.guide.summary || `${g.guide.title}: a guide for Nepali students from Kansas Study Consulting.`,
    path: `/guides/${g.guide.slug}`,
    type: "article",
    modifiedTime: g.guide.updatedAt,
  });
}

export default async function GuidePage({ params }: Props) {
  const data = await getGuide((await params).slug);
  if (!data) notFound();
  const { guide, sources, topicName } = data;
  const words = guide.body.split(/\s+/).length;
  return (
    <>
      <section className="page-hero">
        <div className="container" style={{ maxWidth: 860 }}>
          <ol className="breadcrumb">
            <li>
              <Link href="/">Home</Link>
            </li>
            <li>
              <Link href="/guides">Guides</Link>
            </li>
            <li aria-current="page">{topicName}</li>
          </ol>
          <h1>{guide.title}</h1>
          {guide.summary && <p>{guide.summary}</p>}
          <JsonLd
            data={[
              breadcrumbGraph([
                { name: "Home", path: "/" },
                { name: "Guides", path: "/guides" },
                { name: guide.title, path: `/guides/${guide.slug}` },
              ]),
              {
                "@context": "https://schema.org",
                "@type": "Article",
                headline: guide.title,
                ...(guide.summary && { description: guide.summary }),
                dateModified: guide.updatedAt,
                mainEntityOfPage: `${siteUrl}/guides/${guide.slug}`,
                image: `${siteUrl}${ogImage.url}`,
                author: { "@id": orgId },
                publisher: { "@id": orgId },
                ...(sources.length > 0 && { citation: sources.map((src) => src.url) }),
              },
            ]}
          />
          <p className="guide-hero-meta">
            {Math.max(1, Math.round(words / 200))} min read
            {guide.verifiedOn ? (
              <span className="verified">
                <Icon name="check" size={14} /> Sources checked {day(guide.verifiedOn)}
              </span>
            ) : (
              <span>Updated {day(guide.updatedAt)}</span>
            )}
          </p>
        </div>
      </section>
      <section className="section">
        <div className="container" style={{ maxWidth: 820 }}>
          <RichText text={guide.body} />
          {(sources.length > 0 || guide.changeNote) && (
            <aside className="guide-facts">
              {sources.length > 0 && (
                <>
                  <h2>Sources</h2>
                  <ul>
                    {sources.map((s) => (
                      <li key={s.url}>
                        <a href={s.url} target="_blank" rel="noopener noreferrer">
                          {s.name}
                        </a>
                      </li>
                    ))}
                  </ul>
                  {guide.verifiedOn && <p>We last checked these sources on {day(guide.verifiedOn)}. Rules change, so confirm with the official site before you apply.</p>}
                </>
              )}
              {guide.changeNote && (
                <>
                  <h2>What changed in this update</h2>
                  <p>{guide.changeNote}</p>
                </>
              )}
            </aside>
          )}
        </div>
      </section>
      <CtaBand />
      <RelatedLinks current="/guides/x" />
    </>
  );
}
