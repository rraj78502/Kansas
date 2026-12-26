"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import Pager from "@/components/admin/Pager";
import { useInterestLists } from "@/components/admin/interests/InterestsPanel";
import Icon from "@/components/Icon";
import { AdminApiError, adminApi, applicationStages, formatDateTime, formatMonth, stageLabel, type Application, type DocCount, type Paged, type VisaFlag, appointmentKindLabel, formatDay } from "@/lib/admin";

function VisaChips({ f }: { f?: VisaFlag }) {
  if (!f) return null;
  const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
  return (
    <>
      {f.requestDue && (
        <span className={`ad-chip${f.requestDue < today ? " vp-chip-late" : " vp-chip"}`} title="Visa office request deadline">
          info due {formatDay(f.requestDue)}
        </span>
      )}
      {f.nextAppointment && (
        <span className="ad-chip vp-chip" title={appointmentKindLabel(f.nextKind)}>
          {appointmentKindLabel(f.nextKind).split(" ")[0].toLowerCase()}{" "}
          {new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Kathmandu", weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }).format(
            new Date(f.nextAppointment),
          )}
        </span>
      )}
      {f.waitingDays != null && (
        <span className={`ad-chip${f.delayed ? " vp-chip-late" : " vp-chip"}`} title="Days since the visa was lodged">
          waiting {f.waitingDays} days
        </span>
      )}
    </>
  );
}

function DocChip({ c }: { c?: DocCount }) {
  if (!c || (!c.required && !c.toReview)) return null;
  const done = c.required > 0 && c.done >= c.required;
  return (
    <span className={`ad-chip${done ? " ad-chip-ok" : ""}`} title={`${c.done} of ${c.required} required documents done${c.toReview ? `, ${c.toReview} to review` : ""}`}>
      docs {c.done}/{c.required}
      {c.toReview > 0 && <b> · {c.toReview} to review</b>}
    </span>
  );
}

export default function ApplicationsPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Applications />
    </Suspense>
  );
}

function Applications() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const lists = useInterestLists();
  const view = params.get("view") === "list" ? "list" : "board";
  const stage = params.get("stage") ?? "open";
  const owner = params.get("owner") ?? "";
  const q = params.get("q") ?? "";
  const docs = params.get("docs") ?? "";
  const page = Number(params.get("page") ?? "1") || 1;
  const [data, setData] = useState<(Paged<Application> & { docs?: Record<string, DocCount>; visa?: Record<string, VisaFlag> }) | null>(null);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(q);
  const [moving, setMoving] = useState(0);

  const load = () => {
    const qs = new URLSearchParams({ q, owner, docs, stage: view === "board" ? "" : stage, page: String(page) });
    if (view === "board") qs.set("board", "1");
    return adminApi<Paged<Application> & { docs?: Record<string, DocCount>; visa?: Record<string, VisaFlag> }>(`/applications?${qs}`)
      .then((d) => {
        setData(d);
        setError("");
      })
      .catch((e) => setError(e.message));
  };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => void load(), [q, owner, stage, page, view, docs]);

  function update(next: Record<string, string>) {
    const qs = new URLSearchParams(params);
    for (const [k, v] of Object.entries(next)) {
      if (v || k === "stage") qs.set(k, v);
      else qs.delete(k);
    }
    if (!("page" in next)) qs.delete("page");
    router.replace(`${pathname}${qs.size ? `?${qs}` : ""}`);
  }
  useEffect(() => setSearch(q), [q]);
  useEffect(() => {
    if (search === q) return;
    const t = setTimeout(() => update({ q: search.trim() }), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);

  async function move(a: Application, to: string) {
    setMoving(a.id);
    try {
      await adminApi(`/applications/${a.id}`, { method: "PATCH", body: { stage: to } });
      await load();
    } catch (e) {
      if (e instanceof AdminApiError && Array.isArray(e.data.missing)) {
        setError(`${title(a)} can't move on yet. Still needed: ${(e.data.missing as string[]).join(", ")}. Open the application to review documents.`);
        return;
      }
      setError(e instanceof Error ? e.message : "Couldn't move it.");
    } finally {
      setMoving(0);
    }
  }

  const title = (a: Application) => a.person?.name || "Name not given";
  const facts = (a: Application) => [a.serviceName, a.country, a.university || a.course, a.intake && formatMonth(a.intake)].filter(Boolean).join(" · ");

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Applications</h1>
          <p>Interests that became real work. Move each one through its stages; every move is recorded.</p>
        </div>
        <div className="seg" role="group" aria-label="View">
          <button className={`btn btn-sm ${view === "board" ? "btn-primary" : "btn-light"}`} aria-pressed={view === "board"} onClick={() => update({ view: "" })}>
            <Icon name="columns" size={14} /> Board
          </button>
          <button className={`btn btn-sm ${view === "list" ? "btn-primary" : "btn-light"}`} aria-pressed={view === "list"} onClick={() => update({ view: "list" })}>
            <Icon name="rows" size={14} /> List
          </button>
        </div>
      </div>

      <div className="toolbar">
        <input type="search" placeholder="Search name, phone, university or course…" aria-label="Search" value={search} onChange={(e) => setSearch(e.target.value)} />
        {view === "list" && (
          <select aria-label="Stage" value={stage} onChange={(e) => update({ stage: e.target.value })}>
            <option value="open">In progress</option>
            <option value="">All stages</option>
            {applicationStages.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        )}
        <select aria-label="Documents" value={docs} onChange={(e) => update({ docs: e.target.value })}>
          <option value="">Any documents</option>
          <option value="waiting">Waiting on documents</option>
          <option value="review">Documents to review</option>
        </select>
        <select aria-label="Owner" value={owner} onChange={(e) => update({ owner: e.target.value })}>
          <option value="">Any owner</option>
          <option value="me">Mine</option>
          {lists?.owners.map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      {!data ? (
        <div className="loading">Loading…</div>
      ) : data.total === 0 && !q && !owner && !docs ? (
        <div className="panel empty">
          No applications yet. Open an enquiry and use <strong>Convert to application</strong> on what the person wants.
        </div>
      ) : view === "board" ? (
        <div className="ap-board" aria-label="Applications by stage">
          {applicationStages.map((s) => {
            const items = data.items.filter((a) => a.stage === s.value);
            if (s.done && !items.length) return null;
            return (
              <section key={s.value} className={`ap-col${s.done ? " ap-done" : ""}`} aria-label={`${s.label}: ${items.length}`}>
                <h2>
                  {s.label} <span className="muted">{items.length}</span>
                </h2>
                {items.map((a) => (
                  <article key={a.id} className="ap-card">
                    <Link href={`/admin/applications/${a.id}`}>
                      <strong>{title(a)}</strong>
                    </Link>
                    <span className="sub">{facts(a)}</span>
                    {a.ownerName && <span className="sub">Owner: {a.ownerName}</span>}
                    <DocChip c={data.docs?.[a.id]} />
                    <VisaChips f={data.visa?.[a.id]} />
                    <select
                      aria-label={`Move ${title(a)} to stage`}
                      value={a.stage}
                      disabled={moving === a.id}
                      onChange={(e) => move(a, e.target.value)}
                    >
                      {applicationStages.map((x) => (
                        <option key={x.value} value={x.value}>
                          {x.value === a.stage ? `Stage: ${x.label}` : `Move to ${x.label}`}
                        </option>
                      ))}
                    </select>
                  </article>
                ))}
                {!items.length && <p className="muted ap-empty">None</p>}
              </section>
            );
          })}
        </div>
      ) : (
        <>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Person</th>
                  <th>Application</th>
                  <th>Stage</th>
                  <th>Owner</th>
                  <th>Updated</th>
                </tr>
              </thead>
              <tbody>
                {data.items.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="empty">
                      No applications match these filters.
                    </td>
                  </tr>
                ) : (
                  data.items.map((a) => (
                    <tr key={a.id} className="clickable" onClick={() => router.push(`/admin/applications/${a.id}`)}>
                      <td>
                        <Link href={`/admin/applications/${a.id}`} onClick={(e) => e.stopPropagation()}>
                          <strong>{title(a)}</strong>
                        </Link>
                        <span className="sub">{a.person?.phone}</span>
                      </td>
                      <td>{facts(a)}</td>
                      <td>
                        <span className="tag">{stageLabel(a.stage)}</span>
                        <DocChip c={data.docs?.[a.id]} />
                        <VisaChips f={data.visa?.[a.id]} />
                    <VisaChips f={data.visa?.[a.id]} />
                      </td>
                      <td>{a.ownerName || <span className="muted">Nobody</span>}</td>
                      <td className="muted" style={{ whiteSpace: "nowrap" }}>
                        {formatDateTime(a.updatedAt)}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          {data.total > 0 && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={(p) => update({ page: String(p) })} />}
        </>
      )}
    </>
  );
}
