"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { adminApi, formatDate, type AdminBlogPost } from "@/lib/admin";

export default function BlogAdmin() {
  const [items, setItems] = useState<AdminBlogPost[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<{ items: AdminBlogPost[] }>("/blog")
      .then((d) => setItems(d.items))
      .catch((e) => setError(e.message));
  }, []);
  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Blog</h1>
          <p>Articles on /blog. The newest three published posts also show on the homepage.</p>
        </div>
        <Link className="btn btn-primary" href="/admin/blog/new">
          New post
        </Link>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Post</th>
              <th>Tags</th>
              <th>Status</th>
              <th>Published</th>
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr>
                <td colSpan={4} className="empty">
                  Loading…
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={4} className="empty">
                  No posts yet.
                </td>
              </tr>
            ) : (
              items.map((p) => (
                <tr key={p.id} className="clickable" onClick={() => (window.location.href = `/admin/blog/${p.id}`)}>
                  <td>
                    <Link href={`/admin/blog/${p.id}`} onClick={(e) => e.stopPropagation()}>
                      <strong>{p.title}</strong>
                    </Link>
                    <span className="sub">/blog/{p.slug}</span>
                  </td>
                  <td className="muted">{p.tags.join(", ") || "None"}</td>
                  <td>{p.published ? <span className="badge badge-converted">Published</span> : <span className="badge badge-closed">Draft</span>}</td>
                  <td className="muted">{p.publishedAt ? formatDate(p.publishedAt) : "Not yet"}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}
