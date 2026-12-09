import type { Metadata } from "next";
import Link from "next/link";
import CtaBand from "@/components/CtaBand";
import PageHero from "@/components/PageHero";
import PostGrid from "@/components/PostGrid";
import { getBlogPosts } from "@/lib/content";
import { tagLabel } from "@/lib/blog";
import { pageMeta } from "@/lib/seo";

type Props = { searchParams: Promise<{ tag?: string }> };

export async function generateMetadata({ searchParams }: Props): Promise<Metadata> {
  const { tag } = await searchParams;
  const meta = pageMeta({
    title: tag ? `${tagLabel(tag)}: Study Abroad Blog` : "Study Abroad Blog for Nepali Students",
    description: "Advice for Nepali students on studying in the UK, Australia, Canada and the USA: visas, costs, applications and statements of purpose.",
    path: "/blog",
  });
  // Tag-filtered lists are copies of /blog: keep them out of the index.
  return tag ? { ...meta, robots: { index: false, follow: true } } : meta;
}

export default async function BlogPage({ searchParams }: Props) {
  const tag = ((await searchParams).tag ?? "").toLowerCase();
  const [all, posts] = await Promise.all([getBlogPosts(), tag ? getBlogPosts(tag) : null]);
  const shown = posts ?? all;
  const tags = [...new Set(all.flatMap((p) => p.tags))].sort();
  return (
    <>
      <PageHero path="/blog" title="Study Abroad Blog" crumb="Blog" lead="Practical advice on visas, costs, applications and life abroad, written for Nepali students." />
      <section className="section">
        <div className="container">
          {tags.length > 0 && (
            <nav aria-label="Filter posts by tag">
              <ul className="tag-list blog-tags">
                <li>
                  <Link href="/blog" aria-current={!tag ? "page" : undefined}>
                    All posts
                  </Link>
                </li>
                {tags.map((t) => (
                  <li key={t}>
                    <Link href={`/blog?tag=${t}`} aria-current={tag === t ? "page" : undefined}>
                      {tagLabel(t)}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>
          )}
          {shown.length ? (
            <PostGrid posts={shown} headingLevel={2} />
          ) : (
            <p className="muted-text" style={{ textAlign: "center" }}>
              No posts yet. <Link href="/guides">Read our guides</Link> in the meantime.
            </p>
          )}
        </div>
      </section>
      <CtaBand />
    </>
  );
}
