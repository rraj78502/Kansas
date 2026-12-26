"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import DocumentsPanel from "@/components/admin/documents/DocumentsPanel";
import VisaPanel from "@/components/admin/visa/VisaPanel";
import MoneyPanel from "@/components/admin/invoicing/MoneyPanel";
import { TasksPanel } from "@/components/admin/tasks/Tasks";
import { HistoryList, useInterestLists } from "@/components/admin/interests/InterestsPanel";
import Icon from "@/components/Icon";
import {
  AdminApiError,
  adminApi,
  applicationStages,
  can,
  formatDateTime,
  stageLabel,
  type Application,
  type HistoryEvent,
} from "@/lib/admin";

type Detail = { application: Application; events: HistoryEvent[] };

export default function ApplicationPage() {
  const { id } = useParams<{ id: string }>();
  const lists = useInterestLists();
  const [data, setData] = useState<Detail | null>(null);
  const [form, setForm] = useState({ stage: "", ownerId: 0, university: "", course: "", intake: "", notes: "" });
  const [error, setError] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const { user } = useAdmin();
  const [departureId, setDepartureId] = useState<number | null | undefined>(undefined);
  const [opening, setOpening] = useState(false);
  const [blocked, setBlocked] = useState<{ missing: string[]; canOverride: boolean } | null>(null);
  const [overrideReason, setOverrideReason] = useState("");
  const [docsVersion, setDocsVersion] = useState(0);

  const loadDeparture = () =>
    adminApi<{ id: number | null }>(`/applications/${id}/departure`)
      .then((d) => setDepartureId(d.id))
      .catch(() => setDepartureId(null));
  const load = () =>
    (void loadDeparture(), adminApi<Detail>(`/applications/${id}`))
      .then((d) => {
        setData(d);
        const a = d.application;
        setForm({ stage: a.stage, ownerId: a.ownerId ?? 0, university: a.university, course: a.course, intake: a.intake ?? "", notes: a.notes });
      })
      .catch((e) => setError(e instanceof AdminApiError && e.status === 404 ? "This application doesn't exist." : e.message));
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => void load(), [id]);

  async function moveAnyway(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setFields({});
    try {
      await adminApi(`/applications/${id}`, { method: "PATCH", body: { ...form, override: true, overrideReason } });
      setBlocked(null);
      await load();
      setSaved(true);
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  async function openDeparture() {
    setOpening(true);
    try {
      const d = await adminApi<{ id: number }>(`/applications/${id}/departure`, { method: "POST", body: {} });
      setDepartureId(d.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't start pre-departure.");
    } finally {
      setOpening(false);
    }
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setSaved(false);
    setError("");
    setFields({});
    try {
      await adminApi(`/applications/${id}`, { method: "PATCH", body: form });
      await load();
      setSaved(true);
    } catch (err) {
      if (err instanceof AdminApiError && err.status === 409 && Array.isArray(err.data.missing)) {
        setOverrideReason("");
        setBlocked({ missing: err.data.missing as string[], canOverride: err.data.canOverride === true });
        return;
      }
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  const back = (
    <Link href="/admin/applications" className="back-link">
      <Icon name="arrowLeft" size={16} /> Applications
    </Link>
  );
  if (!data)
    return (
      <>
        {back}
        {error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>}
      </>
    );
  const a = data.application;
  const set = (k: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
    setSaved(false);
    setForm((f) => ({ ...f, [k]: k === "ownerId" ? Number(e.target.value) : e.target.value }));
  };
  const at = applicationStages.findIndex((s) => s.value === a.stage);
  const offPath = a.stage === "visa_refused" || a.stage === "withdrawn";
  const lastMain = applicationStages.findIndex((s) => s.value === "visa_lodged");

  return (
    <>
      {back}
      <div className="admin-head">
        <div>
          <h1>{a.person?.name || "Application"}</h1>
          <p>
            {[a.serviceName, a.country].filter(Boolean).join(" · ")} · started {formatDateTime(a.createdAt)}
            {a.person && (
              <>
                {" · "}
                <Link href={`/admin/enquiries/${a.enquiryId ?? a.person.enquiryId}`}>Open their enquiry</Link>
              </>
            )}
          </p>
        </div>
        <span className="tag">{stageLabel(a.stage)}</span>
      </div>

      <ol className="ap-steps" aria-label="Stages">
        {applicationStages
          .filter((s, i) => (offPath ? i <= lastMain || s.value === a.stage : s.value !== "visa_refused" && s.value !== "withdrawn"))
          .map((s) => {
            const i = applicationStages.findIndex((x) => x.value === s.value);
            const state = s.value === a.stage ? "current" : offPath ? (i <= lastMain ? "done" : "todo") : i < at ? "done" : "todo";
            return (
              <li key={s.value} className={`ap-step ap-${state}`} aria-current={state === "current" ? "step" : undefined}>
                {s.label}
              </li>
            );
          })}
      </ol>

      <div className="detail-grid">
        <form className="panel" onSubmit={save}>
          <h2>Details</h2>
          {error && <div className="alert alert-error">{error}</div>}
          <div className="form-row">
            <div className="field">
              <label htmlFor="ap-stage">Stage</label>
              <select id="ap-stage" value={form.stage} onChange={set("stage")}>
                {applicationStages.map((s) => (
                  <option key={s.value} value={s.value}>
                    {s.label}
                  </option>
                ))}
              </select>
            </div>
            <div className="field">
              <label htmlFor="ap-owner">Owner</label>
              <select id="ap-owner" value={form.ownerId} onChange={set("ownerId")}>
                <option value={0}>Nobody yet</option>
                {lists?.owners.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.name}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div className="form-row">
            <div className="field">
              <label htmlFor="ap-university">University</label>
              <input id="ap-university" value={form.university} onChange={set("university")} />
              {fields.university && <span className="field-error">{fields.university}</span>}
            </div>
            <div className="field">
              <label htmlFor="ap-course">Course</label>
              <input id="ap-course" value={form.course} onChange={set("course")} />
              {fields.course && <span className="field-error">{fields.course}</span>}
            </div>
          </div>
          <div className="field" style={{ maxWidth: 240 }}>
            <label htmlFor="ap-intake">Intake</label>
            <input id="ap-intake" type="month" value={form.intake} onChange={set("intake")} />
            {fields.intake && <span className="field-error">{fields.intake}</span>}
          </div>
          <div className="field">
            <label htmlFor="ap-notes">Notes (staff only)</label>
            <textarea id="ap-notes" rows={5} value={form.notes} onChange={set("notes")} placeholder="Documents received, portal logins kept elsewhere, deadlines…" />
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: "0.75rem" }}>
            <button className="btn btn-primary" disabled={saving}>
              {saving ? "Saving…" : "Save changes"}
            </button>
            {saved && <span className="saved-note">Saved</span>}
          </div>
        </form>
        <section className="panel">
          {departureId ? (
            <div className="alert alert-info dp-app-link">
              <Icon name="plane" size={18} />
              <span>
                Getting ready to fly: travel details, tasks and briefing. <Link href={`/admin/departures/${departureId}`}>Open pre-departure</Link>
              </span>
            </div>
          ) : (
            departureId === null &&
            can(user, "departures.manage") &&
            !offPath && (
              <p className="muted dp-app-link">
                Pre-departure opens by itself at <strong>Visa granted</strong>.{" "}
                <button type="button" className="link-btn" onClick={openDeparture} disabled={opening}>
                  {opening ? "Starting…" : "Start it now"}
                </button>
              </p>
            )
          )}
          <h2>Contact</h2>
          {a.person ? (
            <dl className="dl">
              <dt>Phone</dt>
              <dd>
                <a href={`tel:${a.person.phone.replace(/\s/g, "")}`}>{a.person.phone}</a>
              </dd>
              <dt>Email</dt>
              <dd>{a.person.email ? <a href={`mailto:${a.person.email}`}>{a.person.email}</a> : <span className="muted">Not given</span>}</dd>
            </dl>
          ) : (
            <p className="muted">The person&apos;s enquiries were deleted.</p>
          )}
          <h2 style={{ marginTop: "1.5rem" }}>History</h2>
          <HistoryList items={data.events} nobody="The student" />
        </section>
      </div>

      <div id="documents">
        <DocumentsPanel key={docsVersion} applicationId={Number(id)} onChange={load} />
      </div>
      {can(user, "visas.manage") && (
        <VisaPanel
          applicationId={Number(id)}
          stage={data.application.stage}
          onChange={() => {
            setDocsVersion((n) => n + 1);
            void load();
          }}
        />
      )}

      {can(user, "tasks.use|tasks.all") && <TasksPanel applicationId={Number(id)} />}
      {can(user, "applications.manage") && <MoneyPanel applicationId={Number(id)} stage={data.application.stage} />}

      {blocked && (
        <div className="modal-backdrop" onClick={() => setBlocked(null)}>
          <form className="modal" role="alertdialog" aria-modal="true" aria-labelledby="gate-title" onClick={(e) => e.stopPropagation()} onSubmit={moveAnyway}>
            <h2 id="gate-title">Documents still needed</h2>
            <p className="muted">These required documents aren&apos;t approved (or marked not needed) yet:</p>
            <ul>
              {blocked.missing.map((m) => (
                <li key={m}>{m}</li>
              ))}
            </ul>
            {blocked.canOverride ? (
              <div className="field">
                <label htmlFor="gate-reason">To move on anyway, say why (kept in the history)</label>
                <textarea id="gate-reason" rows={3} value={overrideReason} onChange={(e) => setOverrideReason(e.target.value)} />
                {fields.overrideReason && <span className="field-error">{fields.overrideReason}</span>}
              </div>
            ) : (
              <p className="muted">Review them in the Documents section below, or ask a manager.</p>
            )}
            <div className="modal-actions">
              <button type="button" className="btn btn-light" onClick={() => setBlocked(null)}>
                Close
              </button>
              {blocked.canOverride && (
                <button className="btn btn-primary" disabled={saving}>
                  {saving ? "Moving…" : "Move anyway"}
                </button>
              )}
            </div>
          </form>
        </div>
      )}
    </>
  );
}
