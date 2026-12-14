import Image from "next/image";
import Link from "next/link";
import type { BlogPost } from "@/lib/content";
import { blogDate, tagLabel } from "@/lib/blog";
import Icon from "./Icon";

/** Cards for blog posts. Posts without a featured image get a branded panel. */
export default function PostGrid({ posts, headingLevel = 3 }: { posts: BlogPost[]; headingLevel?: 2 | 3 }) {
  const H = headingLevel === 2 ? "h2" : "h3";
  return (
    <div className="grid grid-3 post-grid">
      {posts.map((p) => (
        <article key={p.slug} className="card post-card">
          <Link href={`/blog/${p.slug}`} className="post-card-media" tabIndex={-1} aria-hidden="true">
            {p.image ? (
              <Image src={p.image} alt="" fill sizes="(max-width: 640px) 100vw, 33vw" unoptimized={p.image.startsWith("/api/")} />
            ) : (
              <span className="post-card-placeholder">
                <span className="post-card-icon">
                  <Icon name="book" size={26} />
                </span>
                <span className="post-card-tag">{tagLabel(p.tags[0] ?? "Study abroad")}</span>
              </span>
            )}
          </Link>
          <div className="post-card-body">
            <p className="post-meta">
              <time dateTime={p.publishedAt ?? p.createdAt}>{blogDate(p.publishedAt ?? p.createdAt)}</time>
            </p>
            <H>
              <Link href={`/blog/${p.slug}`}>{p.title}</Link>
            </H>
            {p.summary && <p>{p.summary}</p>}
            {p.tags.length > 0 && (
              <ul className="tag-list" aria-label="Tags">
                {p.tags.slice(0, 3).map((t) => (
                  <li key={t}>
                    <Link href={`/blog?tag=${t}`}>{tagLabel(t)}</Link>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </article>
      ))}
    </div>
  );
}
