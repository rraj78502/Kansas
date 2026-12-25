"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import Pager from "@/components/admin/Pager";
import { useInterestLists } from "@/components/admin/interests/InterestsPanel";
import Icon from "@/components/Icon";
import {
  adminApi,
  formatDay,
  formatMonth,
  interestStatuses,
  interestStatusLabel,
  todayNepal,
  type Interest,
  type Paged,
} from "@/lib/admin";

export default function InterestsPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Interests />
    </Suspense>
  );
}

const keys = ["q", "status", "service", "country", "intake", "owner", "due", "drafts"] as const;

function Interests() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const lists = useInterestLists();
  const f = Object.fromEntries(keys.map((k) => [k, params.get(k) ?? (k === "status" ? "open" : "")])) as Record<(typeof keys)[number], string>;
  const page = Number(params.get("page") ?? "1") || 1;

  const [data, setData] = useState<Paged<Interest> | null>(null);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(f.q);
  const [picked, setPicked] = useState<number[]>([]);
  const [bulkOwner, setBulkOwner] = useState("");
  const [bulkDate, setBulkDate] = useState("");
  const [bulkNote, setBulkNote] = useState("");
  const [reload, setReload] = useState(0);
  const qs = new URLSearchParams(f);
  const qsKey = qs.toString();

  useEffect(() => {
    const q = new URLSearchParams(qsKey);
    q.set("page", String(page));
    adminApi<Paged<Interest>>(`/interests?${q}`)
      .then((d) => {
        setData(d);
        setError("");
        setPicked([]);
      })
      .catch((e) => setError(e.message));
  }, [qsKey, page, reload]);

  useEffect(() => setSearch(f.q), [f.q]);
  function update(next: Partial<Record<string, string>>) {
    const q = new URLSearchParams(params);
    for (const [k, v] of Object.entries(next)) {
      if (v || k === "status") q.set(k, v ?? "");
      else q.delete(k);
    }
    if (!("page" in next)) q.delete("page");
    router.replace(`${pathname}${q.size ? `?${q}` : ""}`);
  }
  useEffect(() => {
    if (search === f.q) return;
    const t = setTimeout(() => update({ q: search.trim() }), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);

  async function applyBulk() {
    const body: Record<string, unknown> = { ids: picked };
    if (bulkOwner) body.ownerId = Number(bulkOwner);
    if (bulkDate) body.nextFollowUp = bulkDate;
    try {
      const r = await adminApi<{ updated: number }>("/interests/bulk", { method: "POST", body });
      setBulkNote(`${r.updated} updated.`);
      setBulkOwner("");
      setBulkDate("");
      setReload((n) => n + 1);
    } catch (e) {
      setBulkNote(e instanceof Error ? e.message : "Couldn't update.");
    }
  }

  const today = todayNepal();
  const filtered = keys.some((k) => (k === "status" ? f.status !== "open" : f[k]));
  const all = data?.items.map((i) => i.id) ?? [];

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Interests</h1>
          <p>What each lead wants, who is following it up and when. Drafts made from website forms are marked “Check”.</p>
        </div>
        <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
          <Link className="btn btn-light" href="/admin/interests/plan">
            <Icon name="trend" size={16} /> Plan ahead
          </Link>
          <a className="btn btn-light" href={`/api/admin/interests/export?${qs}`}>
            <Icon name="download" size={16} /> Export CSV
          </a>
        </div>
      </div>

      <div className="seg-row in-quick" role="group" aria-label="Quick filters">
        {[
          { label: "All open", next: { status: "open", due: "", drafts: "", owner: "" } },
          { label: "My follow-ups due", next: { status: "open", due: "today", owner: "me", drafts: "" } },
          { label: "Everyone's due", next: { status: "open", due: "today", owner: "", drafts: "" } },
          { label: "Due this week", next: { status: "open", due: "week", owner: "", drafts: "" } },
          { label: "Drafts to check", next: { status: "open", drafts: "1", due: "", owner: "" } },
          { label: "No owner", next: { status: "open", owner: "none", due: "", drafts: "" } },
        ].map((b) => {
          const on = Object.entries(b.next).every(([k, v]) => f[k as keyof typeof f] === v);
          return (
            <button key={b.label} className={`btn btn-sm ${on ? "btn-primary" : "btn-light"}`} aria-pressed={on} onClick={() => update(b.next)}>
              {b.label}
            </button>
          );
        })}
      </div>

      <div className="toolbar">
        <input type="search" placeholder="Search name, phone, course or university…" aria-label="Search" value={search} onChange={(e) => setSearch(e.target.value)} />
        <select aria-label="Status" value={f.status} onChange={(e) => update({ status: e.target.value })}>
          <option value="open">Open (not converted or dropped)</option>
          <option value="">All statuses</option>
          {interestStatuses.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
        <select aria-label="Service" value={f.service} onChange={(e) => update({ service: e.target.value })}>
          <option value="">All services</option>
          {lists?.services.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
        <input aria-label="Country" placeholder="Country" value={f.country} onChange={(e) => update({ country: e.target.value })} style={{ maxWidth: 150 }} />
        <input aria-label="Intake month" type="month" value={f.intake} onChange={(e) => update({ intake: e.target.value })} />
        <select aria-label="Owner" value={f.owner} onChange={(e) => update({ owner: e.target.value })}>
          <option value="">Any owner</option>
          <option value="me">Mine</option>
          <option value="none">No owner</option>
          {lists?.owners.map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
        {filtered && (
          <button className="link-btn" onClick={() => router.replace(pathname)}>
            Clear filters
          </button>
        )}
      </div>

      {picked.length > 0 && (
        <div className="in-bulk" role="region" aria-label="Change selected">
          <strong>{picked.length} selected</strong>
          <select aria-label="Set owner" value={bulkOwner} onChange={(e) => setBulkOwner(e.target.value)}>
            <option value="">Owner: keep</option>
            <option value="0">Nobody</option>
            {lists?.owners.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
          <label>
            Follow-up <input type="date" value={bulkDate} onChange={(e) => setBulkDate(e.target.value)} />
          </label>
          <button className="btn btn-sm" disabled={!bulkOwner && !bulkDate} onClick={applyBulk}>
            Apply
          </button>
          <button className="link-btn" onClick={() => setPicked([])}>
            Clear selection
          </button>
        </div>
      )}
      {bulkNote && <div className="alert alert-ok">{bulkNote}</div>}
      {error && <div className="alert alert-error">{error}</div>}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th style={{ width: 36 }}>
                <input
                  type="checkbox"
                  aria-label="Select all on this page"
                  checked={all.length > 0 && picked.length === all.length}
                  onChange={(e) => setPicked(e.target.checked ? all : [])}
                />
              </th>
              <th>Person</th>
              <th>Wants</th>
              <th>Intake</th>
              <th>Status</th>
              <th>Owner</th>
              <th>Follow-up</th>
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr>
                <td colSpan={7} className="empty">
                  Loading…
                </td>
              </tr>
            ) : data.items.length === 0 ? (
              <tr>
                <td colSpan={7} className="empty">
                  {f.due ? "Nothing due. Nice work." : filtered ? "No interests match these filters." : "No interests yet. They're added from enquiries."}
                </td>
              </tr>
            ) : (
              data.items.map((i) => {
                const late = i.nextFollowUp && i.nextFollowUp < today && i.status !== "converted" && i.status !== "dropped";
                return (
                  <tr key={i.id}>
                    <td>
                      <input
                        type="checkbox"
                        aria-label={`Select ${i.person?.name ?? i.id}`}
                        checked={picked.includes(i.id)}
                        onChange={(e) => setPicked((p) => (e.target.checked ? [...p, i.id] : p.filter((x) => x !== i.id)))}
                      />
                    </td>
                    <td>
                      {i.person ? (
                        <Link href={`/admin/enquiries/${i.enquiryId ?? i.person.enquiryId}`}>
                          <strong>{i.person.name || "Name not given"}</strong>
                        </Link>
                      ) : (
                        <span className="muted">Deleted</span>
                      )}
                      <span className="sub">{i.person?.phone}</span>
                    </td>
                    <td>
                      {i.serviceName}
                      {i.country && ` · ${i.country}`}
                      <span className="sub">{[i.studyLevel, i.course].filter(Boolean).join(" · ")}</span>
                      {i.autoCreated && <span className="pill-warn in-mini">Check</span>}
                      {i.priority === "high" && <span className="tag in-high in-mini">High</span>}
                    </td>
                    <td>{formatMonth(i.intake) || <span className="muted">—</span>}</td>
                    <td>
                      <span className={`badge in-st-${i.status}`}>{interestStatusLabel(i.status)}</span>
                    </td>
                    <td>{i.ownerName || <span className="muted">Nobody</span>}</td>
                    <td className={late ? "in-late-cell" : ""} style={{ whiteSpace: "nowrap" }}>
                      {i.nextFollowUp ? (
                        <>
                          {formatDay(i.nextFollowUp)}
                          {late && <span className="sub">Overdue</span>}
                          {i.nextFollowUp === today && <span className="sub">Today</span>}
                        </>
                      ) : (
                        <span className="muted">—</span>
                      )}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
      {data && data.total > 0 && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={(p) => update({ page: String(p) })} />}
    </>
  );
}
