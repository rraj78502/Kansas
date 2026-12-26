"use client";

import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, can, type DepartureSection, type DepartureTask } from "@/lib/admin";
import { sectionLabels, sectionOrder } from "@/lib/departure";

const blank: DepartureTask = { id: 0, key: "", country: "", section: "documents", label: "", help: "", dueDays: -14, required: true, active: true, sort: 100 };

// "14 days before", "on the day", "7 days after"
function dueText(n: number | null) {
  if (n == null) return "No date";
  if (n === 0) return "Travel day";
  return n < 0 ? `${-n} days before` : `${n} days after`;
}
const slug = (s: string) =>
  s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 40);

export default function DepartureTasksPage() {
  const { user } = useAdmin();
  const edit = can(user, "settings.manage");
  const [items, setItems] = useState<DepartureTask[] | null>(null);
  const [error, setError] = useState("");
  const [form, setForm] = useState<DepartureTask | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [showOff, setShowOff] = useState(false);

  const load = () =>
    adminApi<{ items: DepartureTask[] }>("/departure-tasks")
      .then((d) => setItems(d.items))
      .catch((e) => setError(e.message));
  useEffect(() => void load(), []);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!form) return;
    setSaving(true);
    setFields({});
    setError("");
    try {
      await adminApi(form.id ? `/departure-tasks/${form.id}` : "/departure-tasks", { method: form.id ? "PUT" : "POST", body: form });
      setForm(null);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  const countries = [...new Set((items ?? []).map((t) => t.country))].sort((a, b) => (a === "" ? -1 : b === "" ? 1 : a.localeCompare(b)));
  const set = <K extends keyof DepartureTask>(k: K, v: DepartureTask[K]) => setForm((f) => (f ? { ...f, [k]: v } : f));

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Pre-departure tasks</h1>
          <p>
            What every student ticks off before and after they fly. Due dates count from their flight date. Tasks for one country only show to students going there.
            Write country tasks from official guidance.
          </p>
        </div>
        {edit && (
          <button className="btn btn-primary" onClick={() => (setFields({}), setForm({ ...blank }))}>
            Add a task
          </button>
        )}
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      {form && (
        <form className="panel" onSubmit={save}>
          <h2>{form.id ? "Edit task" : "New task"}</h2>
          <div className="field">
            <label htmlFor="dt-label">Task</label>
            <input
              id="dt-label"
              value={form.label}
              onChange={(e) => setForm((f) => (f ? { ...f, label: e.target.value, key: f.id ? f.key : slug(e.target.value) } : f))}
              placeholder="What the student needs to do"
            />
            {fields.label && <span className="field-error">{fields.label}</span>}
          </div>
          <div className="field">
            <label htmlFor="dt-help">Help (optional)</label>
            <textarea id="dt-help" rows={2} value={form.help} onChange={(e) => set("help", e.target.value)} placeholder="One or two sentences: why, or how" />
          </div>
          <div className="form-row">
            <div className="field">
              <label htmlFor="dt-section">Section</label>
              <select id="dt-section" value={form.section} onChange={(e) => set("section", e.target.value as DepartureSection)}>
                {sectionOrder.map((s) => (
                  <option key={s} value={s}>
                    {sectionLabels[s]}
                  </option>
                ))}
              </select>
              {fields.section && <span className="field-error">{fields.section}</span>}
            </div>
            <div className="field">
              <label htmlFor="dt-country">Country</label>
              <input id="dt-country" value={form.country} onChange={(e) => set("country", e.target.value)} placeholder="Leave empty for every country" list="dt-countries" />
              <datalist id="dt-countries">
                {["United Kingdom", "Australia", "USA", "Canada", "New Zealand"].map((c) => (
                  <option key={c} value={c} />
                ))}
              </datalist>
            </div>
          </div>
          <div className="form-row">
            <div className="field">
              <label htmlFor="dt-due">Due (days from the flight)</label>
              <input
                id="dt-due"
                type="number"
                min={-365}
                max={365}
                value={form.dueDays ?? ""}
                onChange={(e) => set("dueDays", e.target.value === "" ? null : Number(e.target.value))}
              />
              <small className="muted">{dueText(form.dueDays)}. Negative = before the flight; empty = no date.</small>
              {fields.dueDays && <span className="field-error">{fields.dueDays}</span>}
            </div>
            <div className="field">
              <label htmlFor="dt-key">Key</label>
              <input id="dt-key" value={form.key} disabled={!!form.id} onChange={(e) => set("key", e.target.value)} />
              <small className="muted">Students&apos; ticks are saved against this, so it can&apos;t change later.</small>
              {fields.key && <span className="field-error">{fields.key}</span>}
            </div>
          </div>
          <label className="check-row">
            <input type="checkbox" checked={form.required} onChange={(e) => set("required", e.target.checked)} /> Required (counts towards readiness)
          </label>
          <label className="check-row">
            <input type="checkbox" checked={form.active} onChange={(e) => set("active", e.target.checked)} /> Show to students
          </label>
          <div style={{ display: "flex", gap: "0.5rem", marginTop: "0.75rem" }}>
            <button className="btn btn-primary" disabled={saving}>
              {saving ? "Saving…" : "Save"}
            </button>
            <button type="button" className="btn btn-light" onClick={() => setForm(null)}>
              Cancel
            </button>
          </div>
        </form>
      )}

      <label className="check-row" style={{ marginBottom: "0.75rem" }}>
        <input type="checkbox" checked={showOff} onChange={(e) => setShowOff(e.target.checked)} /> Show hidden tasks
      </label>

      {!items ? (
        <div className="loading">Loading…</div>
      ) : (
        countries.map((c) => (
          <section key={c || "all"} className="panel">
            <h2>{c || "Every country"}</h2>
            {sectionOrder.map((sec) => {
              const list = items.filter((t) => t.country === c && t.section === sec && (showOff || t.active));
              if (!list.length) return null;
              return (
                <div key={sec} className="dp-sec">
                  <h3>{sectionLabels[sec]}</h3>
                  <ul className="dp-tasklist">
                    {list.map((t) => (
                      <li key={t.id} className={t.active ? undefined : "dp-off"}>
                        <div>
                          <strong>{t.label}</strong>
                          {!t.required && <em className="muted"> (optional)</em>}
                          {!t.active && <span className="tag dp-ctag">Hidden</span>}
                          {t.help && <span className="sub">{t.help}</span>}
                        </div>
                        <span className="muted dp-due">{dueText(t.dueDays)}</span>
                        {edit && (
                          <button className="btn btn-sm btn-light" onClick={() => (setFields({}), setForm({ ...t }))}>
                            Edit
                          </button>
                        )}
                      </li>
                    ))}
                  </ul>
                </div>
              );
            })}
          </section>
        ))
      )}
    </>
  );
}
