"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import ReadyBar from "@/components/admin/departures/ReadyBar";
import { HistoryList, useInterestLists } from "@/components/admin/interests/InterestsPanel";
import Icon from "@/components/Icon";
import RichText from "@/components/RichText";
import {
  AdminApiError,
  adminApi,
  can,
  formatDateTime,
  stageLabel,
  type Briefing,
  type Departure,
  type GuideSection,
  type HistoryEvent,
  type TaskState,
} from "@/lib/admin";
import { countdown, guideLabels, isStale, pickupLabels, sectionLabels, sectionOrder, shortDay } from "@/lib/departure";

type Detail = { departure: Departure; tasks: TaskState[]; events: HistoryEvent[]; guide: GuideSection[]; briefings: Briefing[] };

const emptyForm = {
  country: "",
  city: "",
  flightDate: "",
  flightDetails: "",
  arrivalDate: "",
  accommodation: "",
  airportPickup: "",
  enrolmentDate: "",
  emergencyContact: "",
  notes: "",
  ownerId: 0,
  briefingId: 0,
  briefingAttended: false,
};

export default function DeparturePage() {
  const { id } = useParams<{ id: string }>();
  const { user } = useAdmin();
  const manage = can(user, "departures.manage");
  const lists = useInterestLists();
  const [data, setData] = useState<Detail | null>(null);
  const [form, setForm] = useState(emptyForm);
  const [error, setError] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [busyKey, setBusyKey] = useState("");

  function take(d: Detail) {
    setData(d);
    const x = d.departure;
    setForm({
      country: x.country,
      city: x.city,
      flightDate: x.flightDate ?? "",
      flightDetails: x.flightDetails,
      arrivalDate: x.arrivalDate ?? "",
      accommodation: x.accommodation,
      airportPickup: x.airportPickup,
      enrolmentDate: x.enrolmentDate ?? "",
      emergencyContact: x.emergencyContact,
      notes: x.notes,
      ownerId: x.ownerId ?? 0,
      briefingId: x.briefingId ?? 0,
      briefingAttended: x.briefingAttended,
    });
  }
  useEffect(() => {
    adminApi<Detail>(`/departures/${id}`)
      .then(take)
      .catch((e) => setError(e instanceof AdminApiError && e.status === 404 ? "This departure doesn't exist." : e.message));
  }, [id]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setSaved(false);
    setError("");
    setFields({});
    try {
      take(await adminApi<Detail>(`/departures/${id}`, { method: "PATCH", body: form }));
      setSaved(true);
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  async function tick(key: string, done: boolean) {
    setBusyKey(key);
    try {
      const d = await adminApi<Detail>(`/departures/${id}/tasks/${key}`, { method: "PUT", body: { done } });
      setData((old) => (old ? { ...old, departure: d.departure, tasks: d.tasks, events: d.events } : d));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setBusyKey("");
    }
  }

  const back = (
    <Link href="/admin/departures" className="back-link">
      <Icon name="arrowLeft" size={16} /> Departures
    </Link>
  );
  if (!data)
    return (
      <>
        {back}
        {error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>}
      </>
    );
  const d = data.departure;
  const set = (k: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
    setSaved(false);
    const v = e.target instanceof HTMLInputElement && e.target.type === "checkbox" ? e.target.checked : e.target.value;
    setForm((f) => ({ ...f, [k]: k === "ownerId" || k === "briefingId" ? Number(v) : v }));
  };
  const err = (k: string) => fields[k] && <span className="field-error">{fields[k]}</span>;
  const guideBySection = Object.fromEntries(data.guide.filter((g) => g.body).map((g) => [g.section, g]));
  const guideCount = Object.keys(guideBySection).length;

  return (
    <>
      {back}
      <div className="admin-head">
        <div>
          <h1>{d.person?.name || "Departure"}</h1>
          <p>
            {[d.university || d.serviceName, d.city, d.country].filter(Boolean).join(" · ")}
            {" · "}
            <Link href={`/admin/applications/${d.applicationId}`}>Application</Link>
            {d.person && (
              <>
                {" · "}
                <Link href={`/admin/enquiries/${d.enquiryId ?? d.person.enquiryId}`}>Enquiry</Link>
              </>
            )}
          </p>
        </div>
        <span className="tag">{stageLabel(d.stage)}</span>
      </div>

      <div className="dp-summary">
        <div>
          <span className="dp-k">Flight</span>
          <strong>{d.flightDate ? shortDay(d.flightDate) : "Not set"}</strong>
          {d.flightDate && <small>{countdown(d.flightDate)}</small>}
        </div>
        <div>
          <span className="dp-k">Ready</span>
          <ReadyBar d={d} />
          <small>
            {d.requiredDone} of {d.requiredTotal} required tasks
          </small>
        </div>
        <div>
          <span className="dp-k">Overdue</span>
          <strong className={d.overdue ? "dp-overdue" : undefined}>{d.overdue}</strong>
          <small>{d.nextTask ? `Next: ${d.nextTask}` : "All done"}</small>
        </div>
        <div>
          <span className="dp-k">Briefing</span>
          <strong>{d.briefingId ? (d.briefingAttended ? "Attended" : "Invited") : "Not yet"}</strong>
          <small>{d.briefingTitle}</small>
        </div>
      </div>

      <div className="detail-grid">
        <div>
          <form className="panel" onSubmit={save}>
            <h2>Travel details</h2>
            <p className="muted">The student can fill these in from their portal too.</p>
            {error && <div className="alert alert-error">{error}</div>}
            <fieldset disabled={!manage} className="dp-fieldset">
              <div className="form-row">
                <div className="field">
                  <label htmlFor="dp-flight">Flight date (leaving Nepal)</label>
                  <input id="dp-flight" type="date" value={form.flightDate} onChange={set("flightDate")} />
                  {err("flightDate")}
                </div>
                <div className="field">
                  <label htmlFor="dp-arrival">Arrival date</label>
                  <input id="dp-arrival" type="date" value={form.arrivalDate} onChange={set("arrivalDate")} />
                  {err("arrivalDate")}
                </div>
              </div>
              <div className="field">
                <label htmlFor="dp-flightdetails">Flight</label>
                <input id="dp-flightdetails" value={form.flightDetails} onChange={set("flightDetails")} placeholder="Airline, flight number, transit" />
                {err("flightDetails")}
              </div>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="dp-country">Country</label>
                  <input id="dp-country" value={form.country} onChange={set("country")} />
                  {err("country")}
                </div>
                <div className="field">
                  <label htmlFor="dp-city">City</label>
                  <input id="dp-city" value={form.city} onChange={set("city")} />
                  {err("city")}
                </div>
              </div>
              <div className="field">
                <label htmlFor="dp-accom">Accommodation</label>
                <input id="dp-accom" value={form.accommodation} onChange={set("accommodation")} placeholder="Hall name or address" />
                {err("accommodation")}
              </div>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="dp-pickup">Airport pickup</label>
                  <select id="dp-pickup" value={form.airportPickup} onChange={set("airportPickup")}>
                    {Object.entries(pickupLabels).map(([v, l]) => (
                      <option key={v} value={v}>
                        {l}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="field">
                  <label htmlFor="dp-enrol">Enrolment / orientation</label>
                  <input id="dp-enrol" type="date" value={form.enrolmentDate} onChange={set("enrolmentDate")} />
                  {err("enrolmentDate")}
                </div>
              </div>

              <h2 style={{ marginTop: "1.25rem" }}>Staff only</h2>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="dp-owner">Owner</label>
                  <select id="dp-owner" value={form.ownerId} onChange={set("ownerId")}>
                    <option value={0}>Nobody yet</option>
                    {lists?.owners.map((o) => (
                      <option key={o.id} value={o.id}>
                        {o.name}
                      </option>
                    ))}
                  </select>
                  {err("ownerId")}
                </div>
                <div className="field">
                  <label htmlFor="dp-briefing">Briefing</label>
                  <select id="dp-briefing" value={form.briefingId} onChange={set("briefingId")}>
                    <option value={0}>None</option>
                    {data.briefings.map((b) => (
                      <option key={b.id} value={b.id}>
                        {b.title} · {formatDateTime(b.startsAt)}
                      </option>
                    ))}
                  </select>
                  {err("briefingId")}
                </div>
              </div>
              {form.briefingId > 0 && (
                <label className="check-row">
                  <input type="checkbox" checked={form.briefingAttended} onChange={set("briefingAttended")} /> Attended the briefing
                </label>
              )}
              <div className="field">
                <label htmlFor="dp-emergency">Family contact in Nepal</label>
                <input id="dp-emergency" value={form.emergencyContact} onChange={set("emergencyContact")} placeholder="Name, relation, phone" />
                {err("emergencyContact")}
              </div>
              <div className="field">
                <label htmlFor="dp-notes">Notes</label>
                <textarea id="dp-notes" rows={4} value={form.notes} onChange={set("notes")} />
                {err("notes")}
              </div>
            </fieldset>
            {manage && (
              <div style={{ display: "flex", alignItems: "center", gap: "0.75rem" }}>
                <button className="btn btn-primary" disabled={saving}>
                  {saving ? "Saving…" : "Save changes"}
                </button>
                {saved && <span className="saved-note">Saved</span>}
              </div>
            )}
          </form>

          <section className="panel">
            <h2>Country guide: {d.country || "no country"}</h2>
            {guideCount === 0 ? (
              <p className="muted">
                No guide for this country yet. The student sees “Ask your counsellor” instead.{" "}
                {can(user, "content.manage") && <Link href={`/admin/country-guides?country=${encodeURIComponent(d.country)}`}>Write it</Link>}
              </p>
            ) : (
              <>
                <p className="muted">
                  {guideCount} of 6 sections written.{" "}
                  <Link href={`/admin/country-guides?country=${encodeURIComponent(d.country)}`}>Open the guide</Link>
                </p>
                <ul className="dp-guide-mini">
                  {Object.entries(guideLabels).map(([k, l]) => {
                    const g = guideBySection[k];
                    return (
                      <li key={k}>
                        {l}:{" "}
                        {g ? (
                          isStale(g.checkedOn) ? (
                            <span className="pill-warn in-mini">Check again</span>
                          ) : (
                            <span className="muted">checked {shortDay(g.checkedOn)}</span>
                          )
                        ) : (
                          <span className="muted">not written</span>
                        )}
                      </li>
                    );
                  })}
                </ul>
                {guideBySection.emergency && (
                  <details>
                    <summary>Emergency section</summary>
                    <RichText text={guideBySection.emergency.body} />
                  </details>
                )}
              </>
            )}
          </section>
        </div>

        <div>
          <section className="panel">
            <h2>Tasks</h2>
            <p className="muted">Ticking here records your name. The student sees the same list.</p>
            {sectionOrder.map((sec) => {
              const items = data.tasks.filter((t) => t.section === sec);
              if (!items.length) return null;
              return (
                <div key={sec} className="dp-sec">
                  <h3>{sectionLabels[sec]}</h3>
                  <ul className="dp-tasks">
                    {items.map((t) => {
                      const late = !t.done && t.required && t.dueDate && t.dueDate < new Date().toISOString().slice(0, 10);
                      return (
                        <li key={t.key} className={t.done ? "dp-done" : undefined}>
                          <label>
                            <input type="checkbox" checked={t.done} disabled={!manage || busyKey === t.key} onChange={(e) => tick(t.key, e.target.checked)} />
                            <span>
                              {t.label}
                              {!t.required && <em className="muted"> (optional)</em>}
                              {t.country && <span className="tag dp-ctag">{t.country}</span>}
                            </span>
                          </label>
                          <small className={late ? "dp-overdue" : "muted"}>
                            {t.done
                              ? `${t.doneBy ? `Ticked by ${t.doneBy}` : "Ticked by the student"}${t.doneAt ? `, ${formatDateTime(t.doneAt)}` : ""}`
                              : t.dueDate
                                ? `Due ${shortDay(t.dueDate)}${late ? " (overdue)" : ""}`
                                : ""}
                          </small>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              );
            })}
          </section>

          <section className="panel">
            <h2>Contact</h2>
            {d.person ? (
              <dl className="dl">
                <dt>Phone</dt>
                <dd>
                  <a href={`tel:${d.person.phone.replace(/\s/g, "")}`}>{d.person.phone}</a>
                </dd>
                <dt>Email</dt>
                <dd>{d.person.email ? <a href={`mailto:${d.person.email}`}>{d.person.email}</a> : <span className="muted">Not given</span>}</dd>
              </dl>
            ) : (
              <p className="muted">The person&apos;s enquiries were deleted.</p>
            )}
            <h2 style={{ marginTop: "1.5rem" }}>History</h2>
            <HistoryList items={data.events} nobody="The student" />
          </section>
        </div>
      </div>
    </>
  );
}
