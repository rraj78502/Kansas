"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import Pager from "@/components/admin/Pager";
import Icon from "@/components/Icon";
import ReadyBar from "@/components/admin/departures/ReadyBar";
import { adminApi, can, type Briefing, type Departure, type Paged } from "@/lib/admin";
import { countdown, daysBetween, nepalToday, shortDay } from "@/lib/departure";
import { useInterestLists } from "@/components/admin/interests/InterestsPanel";

export default function DeparturesPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Departures />
    </Suspense>
  );
}

const views = [
  { value: "", label: "Next 60 days", q: {} },
  { value: "soon", label: "Flying in 2 weeks", q: { days: "14" } },
  { value: "low", label: "Low readiness", q: { low: "1" } },
  { value: "unbriefed", label: "Not briefed", q: { briefing: "none" } },
  { value: "nodate", label: "No flight date", q: { nodate: "1" } },
  { value: "all", label: "Everyone", q: { days: "all" } },
] as const;

function Departures() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { user } = useAdmin();
  const lists = useInterestLists();
  const manage = can(user, "departures.manage");
  const view = params.get("view") ?? "";
  const f = { q: params.get("q") ?? "", owner: params.get("owner") ?? "", country: params.get("country") ?? "" };
  const page = Number(params.get("page") ?? "1") || 1;
  const [data, setData] = useState<Paged<Departure> | null>(null);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(f.q);
  const [picked, setPicked] = useState<number[]>([]);
  const [briefings, setBriefings] = useState<Briefing[]>([]);
  const [target, setTarget] = useState("");
  const [note, setNote] = useState("");

  const qs = new URLSearchParams({ ...Object.fromEntries(Object.entries(f).filter(([, v]) => v)), ...(views.find((v) => v.value === view)?.q ?? {}) });
  const qsKey = qs.toString();
  const load = () => {
    const q = new URLSearchParams(qsKey);
    q.set("page", String(page));
    return adminApi<Paged<Departure>>(`/departures?${q}`)
      .then((d) => (setData(d), setError("")))
      .catch((e) => setError(e.message));
  };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => void load(), [qsKey, page]);
  useEffect(() => {
    if (manage) adminApi<{ items: Briefing[] }>("/briefings").then((d) => setBriefings(d.items.filter((b) => Date.parse(b.startsAt) > Date.now() - 86400000))).catch(() => {});
  }, [manage]);

  function update(next: Record<string, string>) {
    const q = new URLSearchParams(params);
    for (const [k, v] of Object.entries(next)) v ? q.set(k, v) : q.delete(k);
    if (!("page" in next)) q.delete("page");
    setPicked([]);
    router.replace(`${pathname}${q.size ? `?${q}` : ""}`);
  }
  useEffect(() => setSearch(f.q), [f.q]);
  useEffect(() => {
    if (search === f.q) return;
    const t = setTimeout(() => update({ q: search.trim() }), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);

  async function invite() {
    if (!target || !picked.length) return;
    setNote("");
    try {
      const r = await adminApi<{ invited: number }>(`/briefings/${target}/invite`, { method: "POST", body: { departureIds: picked } });
      setNote(`${r.invited} added to the briefing.`);
      setPicked([]);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't add them.");
    }
  }

  const today = nepalToday();
  const items = data?.items ?? [];
  const allPicked = items.length > 0 && items.every((d) => picked.includes(d.id));

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Departures</h1>
          <p>Students with a visa, getting ready to fly. Opens by itself when an application reaches Visa granted.</p>
        </div>
        <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
          {manage && (
            <Link className="btn btn-light" href="/admin/briefings">
              Briefings
            </Link>
          )}
          {manage && (
            <a className="btn btn-light" href={`/api/admin/departures/export?${qs}`}>
              <Icon name="download" size={16} /> Export CSV
            </a>
          )}
        </div>
      </div>

      <div className="seg-row in-quick" role="group" aria-label="Quick filters">
        {views.map((v) => (
          <button key={v.value} className={`btn btn-sm ${view === v.value ? "btn-primary" : "btn-light"}`} aria-pressed={view === v.value} onClick={() => update({ view: v.value })}>
            {v.label}
          </button>
        ))}
      </div>
      <div className="toolbar">
        <input type="search" placeholder="Search name, phone, university or city…" aria-label="Search" value={search} onChange={(e) => setSearch(e.target.value)} />
        <select aria-label="Owner" value={f.owner} onChange={(e) => update({ owner: e.target.value })}>
          <option value="">Any owner</option>
          <option value="me">Mine</option>
          <option value="none">Nobody</option>
          {lists?.owners.map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
        <select aria-label="Country" value={f.country} onChange={(e) => update({ country: e.target.value })}>
          <option value="">Any country</option>
          {["United Kingdom", "Australia", "USA", "Canada", "New Zealand"].map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {note && <div className="alert alert-success">{note}</div>}
      {manage && picked.length > 0 && (
        <div className="dp-bulk">
          <strong>{picked.length} selected</strong>
          {briefings.length ? (
            <>
              <select aria-label="Briefing" value={target} onChange={(e) => setTarget(e.target.value)}>
                <option value="">Choose a briefing…</option>
                {briefings.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.title} · {new Date(b.startsAt).toLocaleDateString("en-GB", { day: "numeric", month: "short", timeZone: "Asia/Kathmandu" })}
                  </option>
                ))}
              </select>
              <button className="btn btn-sm btn-primary" disabled={!target} onClick={invite}>
                Add to briefing
              </button>
            </>
          ) : (
            <span className="muted">
              <Link href="/admin/briefings">Plan a briefing</Link> to invite them.
            </span>
          )}
        </div>
      )}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              {manage && (
                <th className="dp-check">
                  <input
                    type="checkbox"
                    aria-label="Select all"
                    checked={allPicked}
                    onChange={(e) => setPicked(e.target.checked ? items.map((d) => d.id) : [])}
                  />
                </th>
              )}
              <th>Student</th>
              <th>Going to</th>
              <th>Flight</th>
              <th>Ready</th>
              <th>Next</th>
              <th>Briefing</th>
              <th>Owner</th>
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr>
                <td colSpan={8} className="empty">
                  Loading…
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={8} className="empty">
                  {view === "" ? "Nobody is flying in the next 60 days. Try “Everyone” or “No flight date”." : "Nobody here."}
                </td>
              </tr>
            ) : (
              items.map((d) => {
                const soon = d.flightDate && daysBetween(today, d.flightDate) <= 14 && daysBetween(today, d.flightDate) >= 0;
                return (
                  <tr key={d.id}>
                    {manage && (
                      <td className="dp-check">
                        <input
                          type="checkbox"
                          aria-label={`Select ${d.person?.name ?? "student"}`}
                          checked={picked.includes(d.id)}
                          onChange={(e) => setPicked((p) => (e.target.checked ? [...p, d.id] : p.filter((x) => x !== d.id)))}
                        />
                      </td>
                    )}
                    <td>
                      <Link href={`/admin/departures/${d.id}`}>
                        <strong>{d.person?.name || "Name not given"}</strong>
                      </Link>
                      <span className="sub">{d.person?.phone}</span>
                    </td>
                    <td>
                      {[d.city, d.country].filter(Boolean).join(", ") || <span className="muted">—</span>}
                      <span className="sub">{d.university || d.serviceName}</span>
                    </td>
                    <td>
                      {d.flightDate ? (
                        <>
                          <span className={soon ? "dp-soon" : undefined}>{shortDay(d.flightDate)}</span>
                          <span className="sub">{countdown(d.flightDate)}</span>
                        </>
                      ) : (
                        <span className="muted">Not set</span>
                      )}
                    </td>
                    <td>
                      <ReadyBar d={d} />
                    </td>
                    <td>
                      {d.nextTask ? (
                        <>
                          {d.nextTask}
                          {d.overdue > 0 && <span className="sub dp-overdue">{d.overdue} overdue</span>}
                        </>
                      ) : (
                        <span className="pill-ok in-mini">All done</span>
                      )}
                    </td>
                    <td>
                      {d.briefingId ? (
                        d.briefingAttended ? (
                          <span className="pill-ok in-mini">Attended</span>
                        ) : (
                          <>
                            Invited<span className="sub">{d.briefingTitle}</span>
                          </>
                        )
                      ) : (
                        <span className="muted">—</span>
                      )}
                    </td>
                    <td>{d.ownerName || <span className="muted">Nobody</span>}</td>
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
