"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import Pager from "@/components/admin/Pager";
import StatusBadge from "@/components/admin/StatusBadge";
import Icon from "@/components/Icon";
import { adminApi, formatDateTime, leadSource, sourceLabel, sources, statuses, type Enquiry, type Paged } from "@/lib/admin";
import type { LeadForm } from "@/lib/forms";

export default function EnquiriesPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Enquiries />
    </Suspense>
  );
}

function Enquiries() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const q = params.get("q") ?? "";
  const status = params.get("status") ?? "";
  const source = params.get("source") ?? "";
  const form = params.get("form") ?? "";
  const campaign = params.get("campaign") ?? "";
  const page = Number(params.get("page") ?? "1") || 1;

  const [data, setData] = useState<Paged<Enquiry> | null>(null);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(q);
  const [forms, setForms] = useState<LeadForm[]>([]);

  useEffect(() => {
    adminApi<{ items: LeadForm[] }>("/forms")
      .then((r) => setForms(r.items))
      .catch(() => {});
  }, []);

  useEffect(() => setSearch(q), [q]);

  useEffect(() => {
    const qs = new URLSearchParams({ q, status, source, form, campaign, page: String(page), pageSize: "20" });
    adminApi<Paged<Enquiry>>(`/enquiries?${qs}`)
      .then((d) => {
        setData(d);
        setError("");
      })
      .catch((e) => setError(e.message));
  }, [q, status, source, form, campaign, page]);

  function update(next: Record<string, string>) {
    const qs = new URLSearchParams(params);
    for (const [k, v] of Object.entries(next)) {
      if (v) qs.set(k, v);
      else qs.delete(k);
    }
    if (!("page" in next)) qs.delete("page");
    router.replace(`${pathname}${qs.size ? `?${qs}` : ""}`);
  }

  // Debounce typing in the search box.
  useEffect(() => {
    if (search === q) return;
    const t = setTimeout(() => update({ q: search.trim() }), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);

  const exportQs = new URLSearchParams({ q, status, source, form, campaign });
  const filtered = Boolean(q || status || source || form || campaign);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Enquiries</h1>
          <p>Everyone who filled in a form on the website or a lead form.</p>
        </div>
        <a className="btn btn-light" href={`/api/admin/enquiries/export?${exportQs}`} download>
          <Icon name="download" size={16} /> Export CSV
        </a>
      </div>

      <div className="toolbar">
        <input
          type="search"
          placeholder="Search name, email, phone, country, course…"
          aria-label="Search enquiries"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <select aria-label="Filter by status" value={status} onChange={(e) => update({ status: e.target.value })}>
          <option value="">All statuses</option>
          {statuses.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
        <select aria-label="Filter by form" value={source} onChange={(e) => update({ source: e.target.value })}>
          <option value="">All forms</option>
          {sources.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
        {forms.length > 0 && (
          <select aria-label="Filter by lead form" value={form} onChange={(e) => update({ form: e.target.value })}>
            <option value="">Any lead form</option>
            {forms.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name}
              </option>
            ))}
          </select>
        )}
        {campaign && (
          <span className="tag">
            Source: {campaign === "(none)" ? "not tracked" : campaign}{" "}
            <button className="link-btn" aria-label="Remove source filter" onClick={() => update({ campaign: "" })}>
              ×
            </button>
          </span>
        )}
        {filtered && (
          <button className="link-btn" onClick={() => router.replace(pathname)}>
            Clear filters
          </button>
        )}
      </div>

      {error && <div className="alert alert-error">{error}</div>}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Name</th>
              <th>Contact</th>
              <th>Interest</th>
              <th>Form</th>
              <th>Status</th>
              <th>Received</th>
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
                  {filtered ? "No enquiries match these filters." : "No enquiries yet."}
                </td>
              </tr>
            ) : (
              data.items.map((e) => (
                <tr key={e.id} className="clickable" onClick={() => router.push(`/admin/enquiries/${e.id}`)}>
                  <td>
                    <Link href={`/admin/enquiries/${e.id}`} onClick={(ev) => ev.stopPropagation()}>
                      <strong>{e.name || "Name not given"}</strong>
                    </Link>
                  </td>
                  <td>
                    {e.email}
                    <span className="sub">{e.phone}</span>
                  </td>
                  <td>
                    {e.country || <span className="muted">—</span>}
                    <span className="sub">{e.course || e.visaType}</span>
                  </td>
                  <td>
                    <span className="tag">{e.formName || sourceLabel(e.source)}</span>
                    {leadSource(e) && (
                      <span className="sub">
                        {e.campaign ? (
                          <Link href={`/admin/enquiries?campaign=${encodeURIComponent(e.campaign)}`} onClick={(ev) => ev.stopPropagation()}>
                            {e.campaign}
                          </Link>
                        ) : (
                          leadSource(e)
                        )}
                      </span>
                    )}
                  </td>
                  <td>
                    <StatusBadge status={e.status} />
                  </td>
                  <td className="muted" style={{ whiteSpace: "nowrap" }}>
                    {formatDateTime(e.createdAt)}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {data && data.total > 0 && (
        <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={(p) => update({ page: String(p) })} />
      )}
    </>
  );
}
