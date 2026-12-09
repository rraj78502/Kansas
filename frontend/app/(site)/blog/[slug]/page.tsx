import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { notFound } from "next/navigation";
import Icon from "@/components/Icon";
import JsonLd from "@/components/JsonLd";
import PostGrid from "@/components/PostGrid";
import RelatedLinks from "@/components/RelatedLinks";
import RichText from "@/components/RichText";
import ShareButtons from "@/components/ShareButtons";
import { getBlogPost, getBlogPosts } from "@/lib/content";
import { blogDate, tagLabel } from "@/lib/blog";
import { breadcrumbGraph, ogImage, orgId, pageMeta } from "@/lib/seo";
import { siteUrl } from "@/lib/site";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const data = await getBlogPost((await params).slug);
  if (!data) return {};
  const { post } = data;
  const meta = pageMeta({
    title: post.title,
    description: post.metaDescription || post.summary || `${post.title}, from the Kansas Study Consulting blog.`,
    path: `/blog/${post.slug}`,
    type: "article",
    publishedTime: post.publishedAt ?? undefined,
    modifiedTime: post.updatedAt,
  });
  if (post.image) {
    const img = { url: post.image, alt: post.imageAlt };
    meta.openGraph = { ...meta.openGraph, images: [img] };
    meta.twitter = { ...meta.twitter, images: [post.image] };
  }
  return { ...meta, keywords: post.tags.map(tagLabel) };
}

export default async function BlogPostPage({ params }: Props) {
  const data = await getBlogPost((await params).slug);
  if (!data) notFound();
  const { post, minutes } = data;
  const url = `${siteUrl}/blog/${post.slug}`;
  const more = (await getBlogPosts()).filter((p) => p.slug !== post.slug).slice(0, 3);
  const image = post.image ? (post.image.startsWith("http") ? post.image : `${siteUrl}${post.image}`) : `${siteUrl}${ogImage.url}`;
  return (
    <>
      <section className="page-hero">
        <div className="container post-layout">
          <nav aria-label="Breadcrumb">
            <ol className="breadcrumb">
              <li>
                <Link href="/">Home</Link>
              </li>
              <li>
                <Link href="/blog">Blog</Link>
              </li>
              <li aria-current="page">{tagLabel(post.tags[0] ?? "Article")}</li>
            </ol>
          </nav>
          <h1>{post.title}</h1>
          {post.summary && <p>{post.summary}</p>}
          <p className="guide-hero-meta">
            {post.publishedAt && <time dateTime={post.publishedAt}>{blogDate(post.publishedAt)}</time>} · {minutes} min read
          </p>
        </div>
        <JsonLd
          data={[
            breadcrumbGraph([
              { name: "Home", path: "/" },
              { name: "Blog", path: "/blog" },
              { name: post.title, path: `/blog/${post.slug}` },
            ]),
            {
              "@context": "https://schema.org",
              "@type": "BlogPosting",
              headline: post.title,
              description: post.metaDescription || post.summary,
              image,
              ...(post.publishedAt && { datePublished: post.publishedAt }),
              dateModified: post.updatedAt,
              mainEntityOfPage: url,
              url,
              author: { "@id": orgId },
              publisher: { "@id": orgId },
              keywords: post.tags.join(", "),
              wordCount: post.body.split(/\s+/).length,
              inLanguage: "en",
            },
          ]}
        />
      </section>
      <section className="section">
        <div className="container post-layout">
          {post.image && (
            <div className="post-hero-image">
              <Image src={post.image} alt={post.imageAlt} fill priority sizes="(max-width: 820px) 100vw, 780px" unoptimized={post.image.startsWith("/api/")} />
            </div>
          )}
          <ShareButtons url={url} title={post.title} />
          <div className="post-body">
            <RichText text={post.body} />
          </div>
          <div className="post-cta">
            <div>
              <h2>Not sure where you can apply?</h2>
              <p>Answer four quick questions and a counsellor will contact you within 24 hours.</p>
            </div>
            <Link href="/visa-check" className="btn btn-primary">
              Free Visa Check <Icon name="arrow" size={16} />
            </Link>
          </div>
          {post.tags.length > 0 && (
            <ul className="tag-list" aria-label="Tags">
              {post.tags.map((t) => (
                <li key={t}>
                  <Link href={`/blog?tag=${t}`}>{tagLabel(t)}</Link>
                </li>
              ))}
            </ul>
          )}
          <ShareButtons url={url} title={post.title} />
        </div>
      </section>
      {more.length > 0 && (
        <section className="section section-soft">
          <div className="container">
            <h2 style={{ marginBottom: "1.5rem" }}>More from the blog</h2>
            <PostGrid posts={more} />
          </div>
        </section>
      )}
      <RelatedLinks current="/blog/x" />
    </>
  );
}
