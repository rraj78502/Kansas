"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, can, formatDay, visitReasonLabels, type OfficeVisit, type TaskStaff, type VisitStats } from "@/lib/admin";

type Resp = { day: string; today: string; visits: OfficeVisit[]; stats: VisitStats; staff: TaskStaff[]; reasons: string[]; enabled: boolean };

const mins = (from: string, to?: string | null) => Math.max(0, Math.round(((to ? new Date(to).getTime() : Date.now()) - new Date(from).getTime()) / 60000));
const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Kathmandu" });

export default function CheckinsPage() {
  const { user } = useAdmin();
  const [day, setDay] = useState("");
  const [data, setData] = useState<Resp | null>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);
  const [closing, setClosing] = useState<{ v: OfficeVisit; action: "done" | "left" } | null>(null);
  const [, tick] = useState(0);
  const busy = useRef(false);

  const load = useCallback(
    () =>
      adminApi<Resp>(`/check-ins${day ? `?day=${day}` : ""}`)
        .then((d) => {
          setData(d);
          setError("");
        })
        .catch((e) => setError(e.message)),
    [day],
  );
  useEffect(() => {
    void load();
    // Live queue: refresh every 15 s while today's list is open, and update waiting times every minute.
    const a = setInterval(() => !busy.current && (!day || day === data?.today) && load(), 15000);
    const b = setInterval(() => tick((n) => n + 1), 60000);
    return () => {
      clearInterval(a);
      clearInterval(b);
    };
  }, [load, day, data?.today]);

  async function act(v: OfficeVisit, body: Record<string, unknown>) {
    busy.current = true;
    try {
      await adminApi(`/check-ins/${v.id}`, { method: "POST", body });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't update.");
    } finally {
      busy.current = false;
      void load();
    }
  }

  if (!data) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;
  const isToday = data.day === data.today;
  const waiting = data.visits.filter((v) => v.status === "waiting");
  const withStaff = data.visits.filter((v) => v.status === "with_staff");
  const closed = data.visits.filter((v) => v.status === "done" || v.status === "left");
  const s = data.stats;

  const card = (v: OfficeVisit) => (
    <li key={v.id} className={`ci-q ci-q-${v.status}`}>
      <div className="ci-q-num">{v.number}</div>
      <div className="ci-q-main">
        <div className="ci-q-name">
          {v.enquiryId ? <Link href={`/admin/enquiries/${v.enquiryId}`}>{v.name}</Link> : v.name}
          {v.returning ? <span className="tag">Returning</span> : <span className="tag tag-new">New</span>}
          {v.via === "desk" && <span className="muted"> · added at desk</span>}
        </div>
        <div className="ci-q-meta">
          <span>{visitReasonLabels[v.reason] ?? v.reason}</span>
          <a href={`tel:${v.phone.replace(/\s/g, "")}`}>{v.phone}</a>
          {v.applications > 0 && <span>{v.applications} open application{v.applications > 1 ? "s" : ""}</span>}
          {v.owner && <span>Usually sees {v.owner}</span>}
          {v.previousVisit && <span>Last here {formatDay(v.previousVisit)}</span>}
        </div>
        {v.note && <div className="ci-q-note">“{v.note}”</div>}
        {v.outcome && <div className="ci-q-note">{v.outcome}</div>}
      </div>
      <div className="ci-q-side">
        <div className="ci-q-time">
          {v.status === "waiting" && <strong className={mins(v.createdAt) >= 20 ? "tk-late" : ""}>{mins(v.createdAt)} min waiting</strong>}
          {v.status === "with_staff" && v.calledAt && (
            <span>
              With {v.assignedName || "staff"} · {mins(v.calledAt)} min
            </span>
          )}
          {(v.status === "done" || v.status === "left") && (
            <span>
              {v.status === "left" ? "Left" : "Done"} {v.finishedAt && clock(v.finishedAt)}
              {v.status === "done" && v.assignedName && ` · ${v.assignedName}`}
            </span>
          )}
          <small className="muted">Arrived {clock(v.createdAt)}</small>
        </div>
        {isToday && (v.status === "waiting" || v.status === "with_staff") && (
          <div className="ci-q-actions">
            {v.status === "waiting" && (
              <button className="btn btn-sm btn-primary" onClick={() => act(v, { action: "call" })}>
                Call in
              </button>
            )}
            <select
              aria-label={`Assign ${v.name}`}
              value={v.assignedTo ?? 0}
              onChange={(e) => act(v, { action: "assign", assignee: Number(e.target.value) })}
              className="ci-q-assign"
            >
              <option value={0}>{v.status === "waiting" ? "For anyone" : "Not set"}</option>
              {data.staff.map((st) => (
                <option key={st.id} value={st.id}>
                  {v.status === "waiting" ? "For " : ""}
                  {st.id === user.id ? "me" : st.name}
                </option>
              ))}
            </select>
            {v.status === "with_staff" && (
              <button className="btn btn-sm btn-primary" onClick={() => setClosing({ v, action: "done" })}>
                Finish
              </button>
            )}
            {v.status === "waiting" && (
              <button className="link-btn" onClick={() => setClosing({ v, action: "left" })}>
                Left
              </button>
            )}
            {v.status === "with_staff" && (
              <button className="link-btn" onClick={() => act(v, { action: "wait" })}>
                Back to waiting
              </button>
            )}
          </div>
        )}
        {isToday && (v.status === "done" || v.status === "left") && (
          <button className="link-btn ci-undo" onClick={() => act(v, { action: "wait" })}>
            Undo
          </button>
        )}
      </div>
    </li>
  );

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Reception</h1>
          <p>Who is in the office: visitors check in with the QR code at the door, or the front desk adds them.</p>
        </div>
        <div className="vp-actions">
          {can(user, "checkins.manage|checkins.setup") && (
            <Link className="btn btn-light" href="/admin/check-ins/setup">
              QR poster and setup
            </Link>
          )}
          {isToday && (
            <button className="btn btn-primary" onClick={() => setAdding(true)}>
              Add walk-in
            </button>
          )}
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {!data.enabled && (
        <div className="alert alert-warn">
          QR check-in is off, so visitors can&apos;t check themselves in yet. The front desk can still add walk-ins.{" "}
          {can(user, "checkins.setup") && <Link href="/admin/check-ins/setup">Turn it on</Link>}
        </div>
      )}

      <div className="toolbar">
        <label className="ci-day">
          Day{" "}
          <input type="date" value={data.day} max={data.today} onChange={(e) => setDay(e.target.value)} />
        </label>
        {!isToday && (
          <button className="link-btn" onClick={() => setDay("")}>
            Back to today
          </button>
        )}
      </div>

      <div className="tiles">
        <div className="tile">
          <div className="tile-label">{isToday ? "Waiting now" : "Visits"}</div>
          <div className="tile-value">{isToday ? s.waiting : s.visits}</div>
        </div>
        <div className="tile">
          <div className="tile-label">With staff</div>
          <div className="tile-value">{isToday ? s.withStaff : s.done}</div>
          {!isToday && <div className="tile-note">seen</div>}
        </div>
        <div className="tile">
          <div className="tile-label">Average wait</div>
          <div className="tile-value">{s.avgWaitMin != null ? `${Math.round(s.avgWaitMin)} min` : "—"}</div>
        </div>
        <div className="tile">
          <div className="tile-label">{isToday ? "Visitors today" : "New people"}</div>
          <div className="tile-value">{isToday ? s.visits : s.new}</div>
          {isToday && <div className="tile-note">{s.new} new to Kansas</div>}
        </div>
      </div>

      {isToday && (
        <section className="panel">
          <h2>Waiting ({waiting.length})</h2>
          {waiting.length === 0 ? <p className="muted">Nobody is waiting.</p> : <ul className="ci-qlist">{waiting.map(card)}</ul>}
        </section>
      )}
      {isToday && withStaff.length > 0 && (
        <section className="panel">
          <h2>With staff ({withStaff.length})</h2>
          <ul className="ci-qlist">{withStaff.map(card)}</ul>
        </section>
      )}
      <section className="panel">
        <h2>{isToday ? `Finished today (${closed.length})` : `Visits on ${formatDay(data.day)} (${data.visits.length})`}</h2>
        {(isToday ? closed : data.visits).length === 0 ? <p className="muted">None.</p> : <ul className="ci-qlist">{(isToday ? closed : data.visits).map(card)}</ul>}
      </section>

      {adding && <AddWalkIn reasons={data.reasons} onClose={() => setAdding(false)} onAdded={() => (setAdding(false), void load())} />}
      {closing && (
        <CloseVisit
          v={closing.v}
          action={closing.action}
          onClose={() => setClosing(null)}
          onDone={async (outcome) => {
            setClosing(null);
            await act(closing.v, { action: closing.action, outcome });
          }}
        />
      )}
    </>
  );
}

function AddWalkIn({ reasons, onClose, onAdded }: { reasons: string[]; onClose: () => void; onAdded: () => void }) {
  const [f, setF] = useState({ name: "", phone: "", email: "", reason: "counselling", note: "" });
  const [fields, setFields] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState("");
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <form
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="wi-h"
        onClick={(e) => e.stopPropagation()}
        onSubmit={async (e) => {
          e.preventDefault();
          setFields({});
          try {
            const r = await adminApi<{ visit: OfficeVisit; existing: boolean }>("/check-ins", { method: "POST", body: f });
            if (r.existing) setMsg(`${r.visit.name} is already in today's queue as number ${r.visit.number}.`);
            else onAdded();
          } catch (err) {
            if (err instanceof AdminApiError) setFields(err.fields);
          }
        }}
      >
        <h2 id="wi-h">Add a walk-in</h2>
        <p className="muted">For visitors without a phone, or who&apos;d rather tell the desk. They&apos;re matched to their record by phone or email.</p>
        {msg && <div className="alert alert-warn">{msg}</div>}
        <div className="form-row">
          <div className="field">
            <label htmlFor="wi-name">Name</label>
            <input id="wi-name" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} autoFocus />
            {fields.name && <span className="field-error">{fields.name}</span>}
          </div>
          <div className="field">
            <label htmlFor="wi-phone">Phone</label>
            <input id="wi-phone" type="tel" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} />
            {fields.phone && <span className="field-error">{fields.phone}</span>}
          </div>
        </div>
        <div className="form-row">
          <div className="field">
            <label htmlFor="wi-email">Email (optional)</label>
            <input id="wi-email" type="email" value={f.email} onChange={(e) => setF({ ...f, email: e.target.value })} />
            {fields.email && <span className="field-error">{fields.email}</span>}
          </div>
          <div className="field">
            <label htmlFor="wi-reason">Here for</label>
            <select id="wi-reason" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })}>
              {reasons.map((r) => (
                <option key={r} value={r}>
                  {visitReasonLabels[r] ?? r}
                </option>
              ))}
            </select>
          </div>
        </div>
        <div className="field">
          <label htmlFor="wi-note">Note (optional)</label>
          <input id="wi-note" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} />
        </div>
        <div className="vp-actions">
          <button className="btn btn-primary">Add to queue</button>
          <button type="button" className="btn btn-light" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </div>
  );
}

function CloseVisit({ v, action, onClose, onDone }: { v: OfficeVisit; action: "done" | "left"; onClose: () => void; onDone: (outcome: string) => void }) {
  const [outcome, setOutcome] = useState("");
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <form
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="cv-h"
        onClick={(e) => e.stopPropagation()}
        onSubmit={(e) => {
          e.preventDefault();
          onDone(outcome);
        }}
      >
        <h2 id="cv-h">{action === "done" ? `Finish #${v.number} ${v.name}` : `#${v.number} ${v.name} left`}</h2>
        <div className="field">
          <label htmlFor="cv-out">{action === "done" ? "What happened? (optional, kept with the visit)" : "Note (optional)"}</label>
          <textarea id="cv-out" rows={3} value={outcome} onChange={(e) => setOutcome(e.target.value)} autoFocus />
        </div>
        {action === "done" && v.enquiryId && (
          <p className="muted">
            Need a follow-up? Add a task on <Link href={`/admin/enquiries/${v.enquiryId}#tasks`}>their enquiry</Link>.
          </p>
        )}
        <div className="vp-actions">
          <button className="btn btn-primary">{action === "done" ? "Finish visit" : "Mark as left"}</button>
          <button type="button" className="btn btn-light" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </div>
  );
}
