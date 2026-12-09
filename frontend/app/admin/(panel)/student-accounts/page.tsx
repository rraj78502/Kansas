"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Pager from "@/components/admin/Pager";
import { adminApi, formatDate, type Paged, type StudentAccountRow } from "@/lib/admin";

const countries: Record<string, string> = { gb: "UK", us: "USA", au: "Australia", ca: "Canada", in: "India" };

export default function StudentAccountsPage() {
  const [data, setData] = useState<Paged<StudentAccountRow> | null>(null);
  const [q, setQ] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [error, setError] = useState("");

  useEffect(() => {
    const p = new URLSearchParams({ page: String(page) });
    if (query) p.set("q", query);
    adminApi<Paged<StudentAccountRow>>(`/student-accounts?${p}`).then(setData).catch((e) => setError(e.message));
  }, [page, query]);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Student accounts</h1>
          <p>Students who signed in with Google to use interview practice and their checklist.</p>
        </div>
      </div>
      <form className="filters" onSubmit={(e) => { e.preventDefault(); setPage(1); setQuery(q.trim()); }}>
        <input type="search" placeholder="Search name, email, mobile or course" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search students" />
        <button className="btn btn-light">Search</button>
      </form>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Student</th>
              <th>Mobile</th>
              <th>Plans</th>
              <th className="num">Practice sessions</th>
              <th className="num">Average score</th>
              <th>Joined</th>
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr><td colSpan={6} className="empty">Loading…</td></tr>
            ) : data.items.length === 0 ? (
              <tr><td colSpan={6} className="empty">{query ? "No students match." : "No students have signed in yet."}</td></tr>
            ) : (
              data.items.map((s) => (
                <tr key={s.id} className="clickable" onClick={() => (window.location.href = `/admin/student-accounts/${s.id}`)}>
                  <td>
                    <Link href={`/admin/student-accounts/${s.id}`} onClick={(e) => e.stopPropagation()}><strong>{s.name || s.email}</strong></Link>
                    <span className="sub">
                      {s.email} · {s.hasGoogle ? "Google" : "Email"}
                      {!s.emailVerified && " (not confirmed)"}
                    </span>
                  </td>
                  <td>{s.phone ? <a href={`tel:${s.phone}`} onClick={(e) => e.stopPropagation()}>{s.phone}</a> : <span className="muted">Not given</span>}</td>
                  <td className="muted">{[countries[s.destination], s.course].filter(Boolean).join(" · ") || "Not given"}</td>
                  <td className="num">{s.sessions}</td>
                  <td className="num">{s.averageScore != null ? s.averageScore.toFixed(1) : "–"}</td>
                  <td className="muted">{formatDate(s.createdAt)}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {data && data.total > data.pageSize && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={setPage} />}
    </>
  );
}
