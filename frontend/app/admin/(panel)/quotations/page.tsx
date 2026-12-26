"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import Pager from "@/components/admin/Pager";
import Icon from "@/components/Icon";
import { adminApi, formatDateTime, formatDay, formatNpr, quoteStatusLabels, type Paged, type Quotation, type QuoteStatus } from "@/lib/admin";

export default function QuotationsPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Quotations />
    </Suspense>
  );
}

const views = [
  { value: "", label: "All" },
  { value: "replies", label: "Replies waiting" },
  { value: "mine", label: "Mine" },
  { value: "drafts", label: "My drafts" },
  { value: "not_viewed", label: "Sent, not opened" },
  { value: "viewed", label: "Opened, no reply" },
  { value: "accepted", label: "Accepted, not converted" },
  { value: "expiring", label: "Expiring this week" },
];

function Quotations() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const f = { q: params.get("q") ?? "", view: params.get("view") ?? "", status: params.get("status") ?? "" };
  const page = Number(params.get("page") ?? "1") || 1;
  const [data, setData] = useState<Paged<Quotation> | null>(null);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(f.q);
  const qs = new URLSearchParams(Object.entries(f).filter(([, v]) => v));
  const qsKey = qs.toString();

  useEffect(() => {
    const q = new URLSearchParams(qsKey);
    q.set("page", String(page));
    adminApi<Paged<Quotation>>(`/quotations?${q}`)
      .then((d) => (setData(d), setError("")))
      .catch((e) => setError(e.message));
  }, [qsKey, page]);

  function update(next: Record<string, string>) {
    const q = new URLSearchParams(params);
    for (const [k, v] of Object.entries(next)) v ? q.set(k, v) : q.delete(k);
    if (!("page" in next)) q.delete("page");
    router.replace(`${pathname}${q.size ? `?${q}` : ""}`);
  }
  useEffect(() => setSearch(f.q), [f.q]);
  useEffect(() => {
    if (search === f.q) return;
    const t = setTimeout(() => update({ q: search.trim() }), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Quotations</h1>
          <p>Cost estimates sent to leads. Start a quote from an interest on the enquiry page.</p>
        </div>
        <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
          <Link className="btn btn-light" href="/admin/quote-templates">
            Templates
          </Link>
          <Link className="btn btn-light" href="/admin/exchange-rates">
            Exchange rates
          </Link>
          <a className="btn btn-light" href={`/api/admin/quotations/export?${qs}`}>
            <Icon name="download" size={16} /> Export CSV
          </a>
        </div>
      </div>

      <div className="seg-row in-quick" role="group" aria-label="Quick filters">
        {views.map((v) => {
          const on = f.view === v.value && !f.status;
          return (
            <button key={v.value} className={`btn btn-sm ${on ? "btn-primary" : "btn-light"}`} aria-pressed={on} onClick={() => update({ view: v.value, status: "" })}>
              {v.label}
            </button>
          );
        })}
      </div>
      <div className="toolbar">
        <input type="search" placeholder="Search person, phone, title or university…" aria-label="Search" value={search} onChange={(e) => setSearch(e.target.value)} />
        <select aria-label="Status" value={f.status} onChange={(e) => update({ status: e.target.value })}>
          <option value="">Any status</option>
          <option value="open">Open (sent or opened)</option>
          {(Object.keys(quoteStatusLabels) as QuoteStatus[])
            .filter((s) => s !== "superseded")
            .map((s) => (
              <option key={s} value={s}>
                {quoteStatusLabels[s]}
              </option>
            ))}
        </select>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Person</th>
              <th>Quote</th>
              <th className="num">Total</th>
              <th>Status</th>
              <th>Sent</th>
              <th>Valid until</th>
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr>
                <td colSpan={6} className="empty">
                  Loading…
                </td>
              </tr>
            ) : data.items.length === 0 ? (
              <tr>
                <td colSpan={6} className="empty">
                  {f.view === "replies" ? "No replies waiting." : "No quotes here yet. Start one from an interest on an enquiry."}
                </td>
              </tr>
            ) : (
              data.items.map((q) => (
                <tr key={q.id}>
                  <td>
                    {q.person ? (
                      <Link href={`/admin/enquiries/${q.enquiryId ?? q.person.enquiryId}`}>
                        <strong>{q.person.name || "Name not given"}</strong>
                      </Link>
                    ) : (
                      <span className="muted">Deleted</span>
                    )}
                    <span className="sub">{q.person?.phone}</span>
                  </td>
                  <td>
                    <Link href={`/admin/quotations/${q.id}`}>{q.title}</Link>
                    <span className="sub">{[q.serviceName, q.country, q.university].filter(Boolean).join(" · ")}</span>
                  </td>
                  <td className="num">
                    {q.totalNpr != null ? formatNpr(q.totalNpr) : <span className="muted">Draft</span>}
                    {q.budgetNpr != null && q.totalNpr != null && q.totalNpr > q.budgetNpr && <span className="sub qe-over">Over budget</span>}
                  </td>
                  <td>
                    <span className={`badge qs-${q.status}`}>{quoteStatusLabels[q.status]}</span>
                    {q.response === "question" && !q.replyHandled && <span className="pill-warn in-mini">Question</span>}
                    {q.response === "accepted" && !q.replyHandled && <span className="pill-ok in-mini">Reply</span>}
                    {q.viewCount > 0 && <span className="sub">Opened {q.viewCount}×</span>}
                  </td>
                  <td>
                    {q.sentAt ? formatDateTime(q.sentAt) : <span className="muted">—</span>}
                    {q.sentByName && <span className="sub">{q.sentByName}</span>}
                  </td>
                  <td>{formatDay(q.validUntil) || <span className="muted">—</span>}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {data && data.total > 0 && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={(p) => update({ page: String(p) })} />}
    </>
  );
}
