"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { adminApi, formatDateTime, type AdminPage } from "@/lib/admin";

const sectionLabel = { company: "Footer · Company", related: "Footer · Related Links" };

export default function PagesPage() {
  const [pages, setPages] = useState<AdminPage[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    adminApi<{ items: AdminPage[] }>("/pages")
      .then((r) => setPages(r.items))
      .catch((e) => setError(e.message));
  }, []);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Pages</h1>
          <p>Text pages linked from the website footer. A page appears on the site once you publish it.</p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Page</th>
              <th>Where</th>
              <th>Status</th>
              <th>Last edited</th>
            </tr>
          </thead>
          <tbody>
            {!pages ? (
              <tr>
                <td colSpan={4} className="empty">
                  Loading…
                </td>
              </tr>
            ) : (
              pages.map((p) => (
                <tr key={p.slug} className="clickable" onClick={() => (window.location.href = `/admin/pages/${p.slug}`)}>
                  <td>
                    <Link href={`/admin/pages/${p.slug}`} onClick={(e) => e.stopPropagation()}>
                      <strong>{p.title}</strong>
                    </Link>
                    <span className="sub">/p/{p.slug}</span>
                  </td>
                  <td className="muted">{sectionLabel[p.section]}</td>
                  <td>{p.published ? <span className="badge badge-converted">Published</span> : <span className="badge badge-closed">Draft</span>}</td>
                  <td className="muted">{p.body ? formatDateTime(p.updatedAt) : "Not written yet"}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}
