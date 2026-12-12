"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { adminApi, formatDate, type AdminGuide } from "@/lib/admin";

function age(verifiedOn: string | null) {
  if (!verifiedOn) return null;
  return Math.floor((Date.now() - new Date(verifiedOn + "T00:00:00").getTime()) / 86400000);
}

export default function GuidesAdmin() {
  const [items, setItems] = useState<AdminGuide[] | null>(null);
  const [topics, setTopics] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<{ items: AdminGuide[]; topics: Record<string, string> }>("/guides")
      .then((d) => { setItems(d.items); setTopics(d.topics); })
      .catch((e) => setError(e.message));
  }, []);
  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Guides</h1>
          <p>Dated guides on the website. Each shows its official sources and when you last checked them, so recheck them regularly.</p>
        </div>
        <Link className="btn btn-primary" href="/admin/guides/new">New guide</Link>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Guide</th>
              <th>Topic</th>
              <th>Status</th>
              <th>Sources checked</th>
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr><td colSpan={4} className="empty">Loading…</td></tr>
            ) : items.length === 0 ? (
              <tr><td colSpan={4} className="empty">No guides yet.</td></tr>
            ) : (
              items.map((g) => {
                const days = age(g.verifiedOn);
                return (
                  <tr key={g.slug} className="clickable" onClick={() => (window.location.href = `/admin/guides/${g.slug}`)}>
                    <td>
                      <Link href={`/admin/guides/${g.slug}`} onClick={(e) => e.stopPropagation()}><strong>{g.title}</strong></Link>
                      <span className="sub">/guides/{g.slug}</span>
                    </td>
                    <td className="muted">{topics[g.topic] ?? g.topic}</td>
                    <td>{g.published ? <span className="badge badge-converted">Published</span> : <span className="badge badge-closed">Draft</span>}</td>
                    <td>
                      {g.verifiedOn ? (
                        <>
                          {formatDate(g.verifiedOn + "T00:00:00")}
                          {days !== null && days > 90 && <span className="badge badge-new" style={{ marginLeft: 8 }}>Recheck</span>}
                        </>
                      ) : <span className="muted">Not recorded</span>}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}
