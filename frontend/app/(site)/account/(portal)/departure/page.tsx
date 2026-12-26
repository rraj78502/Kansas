"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import RichText from "@/components/RichText";
import { useAccount } from "@/components/account/AccountProvider";
import { countdown, daysBetween, guideLabels, guideOrder, isStale, nepalToday, phaseOf, phases, pickupLabels, sectionLabels, shortDay } from "@/lib/departure";
import type { StudentDeparture, StudentTask } from "@/lib/departure-student";
import { StudentApiError, studentApi } from "@/lib/student";

const emptyForm = { flightDate: "", arrivalDate: "", flightDetails: "", city: "", accommodation: "", airportPickup: "", enrolmentDate: "" };
const when = (iso: string) =>
  new Intl.DateTimeFormat("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "numeric", minute: "2-digit", timeZone: "Asia/Kathmandu" }).format(new Date(iso));

export default function DeparturePage() {
  const { student } = useAccount();
  const [items, setItems] = useState<StudentDeparture[] | null>(null);
  const [pick, setPick] = useState(0);
  const [error, setError] = useState("");

  useEffect(() => {
    studentApi<{ items: StudentDeparture[] }>("/departures")
      .then((d) => setItems(d.items))
      .catch((e) => setError(e.message));
  }, []);

  if (error) return <div className="alert alert-error">{error}</div>;
  if (!items) return <div className="loading">Loading…</div>;
  if (!items.length)
    return (
      <div className="account-card dp-empty">
        <h1>Getting ready to fly</h1>
        <p className="muted-text">
          This opens once your visa is granted: your travel details, a countdown to your flight, and a checklist of what to sort out before and after you land.
        </p>
        <p className="muted-text">
          If you already have your visa, ask your counsellor to set it up. It works with the email you signed in with
          {student?.email && (
            <>
              {" "}
              (<strong>{student.email}</strong>)
            </>
          )}
          .
        </p>
        <Link className="btn btn-light" href="/pre-departure">
          How we help before you fly
        </Link>
      </div>
    );

  const d = items[Math.min(pick, items.length - 1)];
  return (
    <>
      {items.length > 1 && (
        <div className="seg-row" role="group" aria-label="Your departures">
          {items.map((x, i) => (
            <button key={x.id} className={`btn btn-sm ${i === pick ? "btn-primary" : "btn-light"}`} onClick={() => setPick(i)}>
              {x.university || x.country}
            </button>
          ))}
        </div>
      )}
      <DepartureView key={d.id} initial={d} onChange={(n) => setItems((all) => all && all.map((x) => (x.id === n.id ? n : x)))} />
    </>
  );
}

function DepartureView({ initial: d, onChange }: { initial: StudentDeparture; onChange: (d: StudentDeparture) => void }) {
  const [form, setForm] = useState(emptyForm);
  const [editing, setEditing] = useState(false);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");

  useEffect(() => {
    setForm({
      flightDate: d.flightDate ?? "",
      arrivalDate: d.arrivalDate ?? "",
      flightDetails: d.flightDetails,
      city: d.city,
      accommodation: d.accommodation,
      airportPickup: d.airportPickup,
      enrolmentDate: d.enrolmentDate ?? "",
    });
  }, [d]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setFields({});
    setError("");
    try {
      const r = await studentApi<{ departure: StudentDeparture }>(`/departures/${d.id}`, { method: "PUT", body: form });
      onChange(r.departure);
      setEditing(false);
    } catch (err) {
      if (err instanceof StudentApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }
  async function tick(t: StudentTask, done: boolean) {
    setBusy(t.key);
    try {
      const r = await studentApi<{ departure: StudentDeparture }>(`/departures/${d.id}/tasks/${t.key}`, { method: "PUT", body: { done } });
      onChange(r.departure);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setBusy("");
    }
  }

  const today = nepalToday();
  const pct = d.requiredTotal ? Math.round((d.requiredDone * 100) / d.requiredTotal) : 0;
  const days = d.flightDate ? daysBetween(today, d.flightDate) : null;
  const open = d.tasks.filter((t) => !t.done);
  const nextUp = open.filter((t) => t.dueDate).sort((a, b) => (a.dueDate! < b.dueDate! ? -1 : 1));
  const guide = Object.fromEntries(d.guide.map((g) => [g.section, g]));
  const set = (k: keyof typeof emptyForm) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => setForm((f) => ({ ...f, [k]: e.target.value }));
  const err = (k: string) => fields[k] && <span className="field-error">{fields[k]}</span>;
  const handLuggage = d.tasks.filter((t) => t.section === "documents" || t.key === "adaptor-charger");

  return (
    <div className="dp-portal">
      <header className="dp-hero">
        <div>
          <p className="dp-eyebrow">
            <Icon name="plane" size={16} /> Getting ready to fly
          </p>
          <h1>{[d.university, d.city || d.country].filter(Boolean).join(", ") || d.country}</h1>
          <p className="muted-text">{[d.course, d.stage].filter(Boolean).join(" · ")}</p>
        </div>
        <div className="dp-count">
          {days == null ? (
            <>
              <strong>?</strong>
              <span>Add your flight date below</span>
            </>
          ) : days >= 0 ? (
            <>
              <strong>{days}</strong>
              <span>{days === 1 ? "day to go" : "days to go"}</span>
            </>
          ) : (
            <>
              <strong>
                <Icon name="check" size={28} />
              </strong>
              <span>You flew on {shortDay(d.flightDate)}</span>
            </>
          )}
        </div>
      </header>

      {error && <div className="alert alert-error">{error}</div>}

      <div className="dp-ready-row">
        <div className="dp-bar dp-ok">
          <span style={{ width: `${pct}%` }} />
        </div>
        <span>
          <strong>{pct}% ready</strong> · {d.requiredDone} of {d.requiredTotal} must-do tasks done
        </span>
        <button className="btn btn-sm btn-light dp-noprint" onClick={() => window.print()}>
          Print travel-day sheet
        </button>
      </div>

      {nextUp.length > 0 && (
        <div className="account-card dp-next">
          <h2>Next up</h2>
          <ul>
            {nextUp.slice(0, 3).map((t) => (
              <li key={t.key} className={t.dueDate! < today ? "dp-late" : undefined}>
                <span>{t.label}</span>
                <small>{t.dueDate! < today ? `was due ${shortDay(t.dueDate)}` : `by ${shortDay(t.dueDate)}`}</small>
              </li>
            ))}
          </ul>
        </div>
      )}

      <div className="dp-cols">
        <section className="account-card">
          <div className="dp-card-head">
            <h2>My travel details</h2>
            {!editing && (
              <button className="btn btn-sm btn-light dp-noprint" onClick={() => setEditing(true)}>
                {d.flightDate ? "Edit" : "Add"}
              </button>
            )}
          </div>
          {!editing ? (
            <dl className="dp-dl">
              <dt>Flight</dt>
              <dd>
                {d.flightDate ? `${shortDay(d.flightDate)} (${countdown(d.flightDate)})` : <span className="muted-text">Not added yet</span>}
                {d.flightDetails && <small>{d.flightDetails}</small>}
              </dd>
              <dt>Arrival</dt>
              <dd>{shortDay(d.arrivalDate) || <span className="muted-text">—</span>}</dd>
              <dt>Staying at</dt>
              <dd>{d.accommodation || <span className="muted-text">—</span>}</dd>
              <dt>Airport pickup</dt>
              <dd>{pickupLabels[d.airportPickup] ?? d.airportPickup}</dd>
              <dt>Enrolment</dt>
              <dd>{shortDay(d.enrolmentDate) || <span className="muted-text">—</span>}</dd>
            </dl>
          ) : (
            <form onSubmit={save}>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="sd-flight">Flight date (leaving Nepal)</label>
                  <input id="sd-flight" type="date" value={form.flightDate} onChange={set("flightDate")} />
                  {err("flightDate")}
                </div>
                <div className="field">
                  <label htmlFor="sd-arrival">Arrival date</label>
                  <input id="sd-arrival" type="date" value={form.arrivalDate} onChange={set("arrivalDate")} />
                  {err("arrivalDate")}
                </div>
              </div>
              <div className="field">
                <label htmlFor="sd-details">Airline and flight number</label>
                <input id="sd-details" value={form.flightDetails} onChange={set("flightDetails")} placeholder="e.g. airline, flight number, where you change planes" />
                {err("flightDetails")}
              </div>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="sd-city">City</label>
                  <input id="sd-city" value={form.city} onChange={set("city")} />
                  {err("city")}
                </div>
                <div className="field">
                  <label htmlFor="sd-pickup">Airport pickup</label>
                  <select id="sd-pickup" value={form.airportPickup} onChange={set("airportPickup")}>
                    {Object.entries(pickupLabels).map(([v, l]) => (
                      <option key={v} value={v}>
                        {l}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
              <div className="field">
                <label htmlFor="sd-accom">Where you will stay</label>
                <input id="sd-accom" value={form.accommodation} onChange={set("accommodation")} placeholder="Hall name or address" />
                {err("accommodation")}
              </div>
              <div className="field" style={{ maxWidth: 240 }}>
                <label htmlFor="sd-enrol">Enrolment or orientation date</label>
                <input id="sd-enrol" type="date" value={form.enrolmentDate} onChange={set("enrolmentDate")} />
                {err("enrolmentDate")}
              </div>
              <div style={{ display: "flex", gap: "0.5rem" }}>
                <button className="btn btn-primary" disabled={saving}>
                  {saving ? "Saving…" : "Save"}
                </button>
                <button type="button" className="btn btn-light" onClick={() => setEditing(false)}>
                  Cancel
                </button>
              </div>
            </form>
          )}
        </section>

        <section className="account-card">
          <h2>Pre-departure briefing</h2>
          {d.briefing ? (
            <>
              <p>
                <strong>{d.briefing.title}</strong>
              </p>
              <p className="muted-text">
                {when(d.briefing.startsAt)}
                {d.briefing.place && (
                  <>
                    <br />
                    {/^https?:\/\//.test(d.briefing.place) ? (
                      <a href={d.briefing.place} target="_blank" rel="noopener noreferrer">
                        Join online
                      </a>
                    ) : (
                      d.briefing.place
                    )}
                  </>
                )}
              </p>
              {d.briefing.attended && <span className="pill-ok">You attended</span>}
            </>
          ) : (
            <p className="muted-text">
              We run group briefings before each intake: what to expect at the airport, your first week, and your questions answered. Your counsellor will invite you.
            </p>
          )}
        </section>
      </div>

      <section className="account-card dp-timeline">
        <h2>Your checklist</h2>
        <p className="muted-text">
          {d.flightDate ? "Dates count back from your flight." : "Add your flight date to see when each task is due."} Tick things off as you go. Your counsellor sees your
          progress.
        </p>
        {[...phases, { key: "any", label: "Any time" }].map((p) => {
          const list = d.tasks.filter((t) => phaseOf(t.dueDays) === p.key);
          if (!list.length) return null;
          return (
            <div key={p.key} className="dp-phase">
              <h3>{p.label}</h3>
              <ul className="dp-tasks">
                {list.map((t) => {
                  const late = !t.done && t.dueDate && t.dueDate < today;
                  return (
                    <li key={t.key} className={t.done ? "dp-done" : undefined}>
                      <label>
                        <input type="checkbox" checked={t.done} disabled={busy === t.key} onChange={(e) => tick(t, e.target.checked)} />
                        <span>
                          {t.label}
                          {!t.required && <em className="muted-text"> (optional)</em>}
                          {t.help && <small className="dp-help">{t.help}</small>}
                        </span>
                      </label>
                      <small className={late ? "dp-overdue" : "muted-text"}>
                        <span className="dp-sectag">{sectionLabels[t.section]}</span>
                        {t.done ? (t.byStaff ? " · ticked by Kansas" : "") : t.dueDate ? ` · ${late ? "was due" : "by"} ${shortDay(t.dueDate)}` : ""}
                      </small>
                    </li>
                  );
                })}
              </ul>
            </div>
          );
        })}
      </section>

      <section className="account-card">
        <h2>Arriving in {d.country || "your country"}</h2>
        <p className="muted-text">Written by our team from official sources. Rules change, so check the source links and ask us if anything is unclear.</p>
        <div className="dp-guide">
          {guideOrder.map((k) => {
            const g = guide[k];
            return (
              <details key={k} className="dp-gitem" open={k === "emergency" && !!g}>
                <summary>{guideLabels[k]}</summary>
                {g ? (
                  <>
                    <RichText text={g.body} />
                    <p className="dp-sources">
                      Sources: {g.sources}
                      <br />
                      {isStale(g.checkedOn) ? "Not checked recently: confirm with your counsellor." : `Checked ${shortDay(g.checkedOn)}.`}
                    </p>
                  </>
                ) : (
                  <p className="muted-text">Ask your counsellor about this. We&apos;re still writing it for {d.country || "this country"}.</p>
                )}
              </details>
            );
          })}
        </div>
      </section>

      {/* Printed instead of the page: one sheet for the airport. */}
      <div className="dp-print-sheet" aria-hidden="true">
        <h1>Travel day sheet</h1>
        <p>
          {[d.university, d.city, d.country].filter(Boolean).join(", ")}
        </p>
        <table>
          <tbody>
            <tr>
              <th>Flight</th>
              <td>
                {shortDay(d.flightDate)} {d.flightDetails}
              </td>
            </tr>
            <tr>
              <th>Arrival</th>
              <td>{shortDay(d.arrivalDate)}</td>
            </tr>
            <tr>
              <th>Staying at</th>
              <td>{d.accommodation}</td>
            </tr>
            <tr>
              <th>Airport pickup</th>
              <td>{pickupLabels[d.airportPickup]}</td>
            </tr>
            <tr>
              <th>Enrolment</th>
              <td>{shortDay(d.enrolmentDate)}</td>
            </tr>
          </tbody>
        </table>
        <h2>In your hand luggage</h2>
        <ul>
          {handLuggage.map((t) => (
            <li key={t.key}>☐ {t.label}</li>
          ))}
        </ul>
        {guide.emergency && (
          <>
            <h2>Emergency</h2>
            <RichText text={guide.emergency.body} />
          </>
        )}
        <p className="dp-print-foot">Kansas Study Consulting · kansas.edu.np</p>
      </div>
    </div>
  );
}
