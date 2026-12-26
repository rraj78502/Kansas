"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, appointmentKindLabel, can, formatDay } from "@/lib/admin";

type Appt = { id: number; applicationId: number; name: string; country: string; kind: string; startsAt: string; place: string; status: string; ownerName: string };
type Req = { id: number; applicationId: number; name: string; country: string; dueOn: string; summary: string; ownerName: string };
type Wait = { applicationId: number; name: string; country: string; lodgedOn: string; days: number; usualDays: number; ownerName: string };
type Dec = { applicationId: number; name: string; country: string; decision: string; decidedOn: string; ownerName: string };
type Week = { appointments: Appt[]; missed: Appt[]; requests: Req[]; delayed: Wait[]; refused: Dec[] };

const dayKey = (iso: string) => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date(iso));
const time = (iso: string) => new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Kathmandu", hour: "2-digit", minute: "2-digit" }).format(new Date(iso));
const today = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());

export default function VisaWeekPage() {
  const { user } = useAdmin();
  const [owner, setOwner] = useState("");
  const [days, setDays] = useState(7);
  const [data, setData] = useState<{ week: Week; days: number; full: boolean } | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    adminApi<{ week: Week; days: number; full: boolean }>(`/visa/week?days=${days}&owner=${owner}`)
      .then(setData)
      .catch((e) => setError(e.message));
  }, [owner, days]);

  if (error) return <div className="alert alert-error">{error}</div>;
  if (!data) return <div className="loading">Loading…</div>;
  const w = data.week;
  const byDay = new Map<string, Appt[]>();
  for (const a of w.appointments) byDay.set(dayKey(a.startsAt), [...(byDay.get(dayKey(a.startsAt)) ?? []), a]);
  const link = (id: number, name: string) => (data.full ? <Link href={`/admin/applications/${id}#visa`}>{name}</Link> : name);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>{data.full ? "Visa this week" : "Visa appointments today"}</h1>
          <p>{data.full ? "Appointments, visa office deadlines, and applications to follow up." : "Students with a visa appointment today."}</p>
        </div>
        {data.full && (
          <div className="vp-filters no-print">
            <select aria-label="Whose" value={owner} onChange={(e) => setOwner(e.target.value)}>
              <option value="">Everyone&apos;s</option>
              <option value="me">Mine</option>
            </select>
            <select aria-label="Days" value={days} onChange={(e) => setDays(Number(e.target.value))}>
              <option value={1}>Today</option>
              <option value={7}>7 days</option>
              <option value={14}>14 days</option>
              <option value={31}>31 days</option>
            </select>
            <button className="btn btn-light" onClick={() => window.print()}>
              Print
            </button>
          </div>
        )}
      </div>

      {w.refused.length > 0 && (
        <section className="panel vp-alert">
          <h2>Refusals in the last 14 days</h2>
          <ul className="vp-list vp-plain">
            {w.refused.map((d) => (
              <li key={d.applicationId}>
                {link(d.applicationId, d.name)} · {d.country} · {formatDay(d.decidedOn)} {d.ownerName && <span className="muted">· {d.ownerName}</span>}
              </li>
            ))}
          </ul>
          <p className="muted">Make sure each student has been called and the letter gone through with them.</p>
        </section>
      )}

      {data.full && w.requests.length > 0 && (
        <section className="panel">
          <h2>Visa office deadlines</h2>
          <ul className="vp-list vp-plain">
            {w.requests.map((r) => (
              <li key={r.id} className={r.dueOn < today() ? "vp-late" : undefined}>
                <strong>{formatDay(r.dueOn)}</strong> · {link(r.applicationId, r.name)} · {r.country}: {r.summary}{" "}
                {r.ownerName && <span className="muted">· {r.ownerName}</span>}
              </li>
            ))}
          </ul>
        </section>
      )}

      <section className="panel">
        <h2>Appointments</h2>
        {w.appointments.length === 0 && <p className="muted">No appointments booked.</p>}
        {[...byDay.entries()].map(([day, list]) => (
          <div key={day} className="vp-day">
            <h3>{day === today() ? "Today" : formatDay(day)}</h3>
            <table>
              <tbody>
                {list.map((a) => (
                  <tr key={a.id}>
                    <td className="vp-time">{time(a.startsAt)}</td>
                    <td>
                      <strong>{link(a.applicationId, a.name)}</strong> <span className="muted">· {a.country}</span>
                    </td>
                    <td>{appointmentKindLabel(a.kind)}</td>
                    <td>{a.place}</td>
                    <td className="muted">{a.status === "attended" ? "attended" : a.ownerName}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ))}
      </section>

      {data.full && w.missed.length > 0 && (
        <section className="panel">
          <h2>Still marked booked, date passed</h2>
          <p className="muted">Mark each one attended, missed or rescheduled.</p>
          <ul className="vp-list vp-plain">
            {w.missed.map((a) => (
              <li key={a.id}>
                {formatDay(dayKey(a.startsAt))} {time(a.startsAt)} · {link(a.applicationId, a.name)} · {appointmentKindLabel(a.kind)}
              </li>
            ))}
          </ul>
        </section>
      )}

      {data.full && w.delayed.length > 0 && (
        <section className="panel">
          <h2>Waiting longer than usual</h2>
          <ul className="vp-list vp-plain">
            {w.delayed.map((d) => (
              <li key={d.applicationId}>
                {link(d.applicationId, d.name)} · {d.country} · lodged {formatDay(d.lodgedOn)}, {d.days} days (usual {d.usualDays})
                {d.ownerName && <span className="muted"> · {d.ownerName}</span>}
              </li>
            ))}
          </ul>
          <p className="muted">Check for news and update the student.</p>
        </section>
      )}

      {can(user, "settings.manage") && <WaitTimes />}
    </>
  );
}

function WaitTimes() {
  const [items, setItems] = useState<{ country: string; usualDays: number }[] | null>(null);
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<{ items: { country: string; usualDays: number }[] }>("/visa-waits")
      .then((d) => setItems(d.items))
      .catch(() => setItems([]));
  }, []);
  if (!items) return null;
  return (
    <section className="panel no-print">
      <h2>Usual waiting times</h2>
      <p className="muted">
        Days from lodging to a decision that count as normal for each country, from your own experience or the official processing times. An application
        waiting longer is flagged. Leave a country out to never flag it.
      </p>
      {error && <div className="alert alert-error">{error}</div>}
      {items.map((it, i) => (
        <div key={i} className="vp-wait">
          <input aria-label="Country" value={it.country} onChange={(e) => setItems(items.map((x, j) => (j === i ? { ...x, country: e.target.value } : x)))} placeholder="Country" />
          <input
            aria-label="Usual days"
            type="number"
            min={1}
            max={365}
            value={it.usualDays}
            onChange={(e) => setItems(items.map((x, j) => (j === i ? { ...x, usualDays: Number(e.target.value) } : x)))}
          />{" "}
          days
          <button className="link-btn" onClick={() => setItems(items.filter((_, j) => j !== i))}>
            Remove
          </button>
        </div>
      ))}
      <div className="vp-actions">
        <button className="btn btn-light btn-sm" onClick={() => setItems([...items, { country: "", usualDays: 30 }])}>
          Add country
        </button>
        <button
          className="btn btn-primary btn-sm"
          onClick={async () => {
            setError("");
            setMsg("");
            try {
              const d = await adminApi<{ items: { country: string; usualDays: number }[] }>("/visa-waits", { method: "PUT", body: { items } });
              setItems(d.items);
              setMsg("Saved.");
            } catch (e) {
              setError(e instanceof AdminApiError ? Object.values(e.fields)[0] ?? e.message : "Couldn't save.");
            }
          }}
        >
          Save
        </button>
        {msg && <span className="muted">{msg}</span>}
      </div>
    </section>
  );
}
