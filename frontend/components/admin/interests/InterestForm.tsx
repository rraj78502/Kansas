"use client";

import { useId, useState } from "react";
import { AdminApiError, interestCountries, priorities, studyLevels, type Interest, type Owner, type Service } from "@/lib/admin";

export type InterestDraft = {
  serviceId: number;
  country: string;
  studyLevel: string;
  course: string;
  university: string;
  intake: string;
  budgetNpr: number;
  priority: string;
  ownerId: number;
  nextFollowUp: string;
  notes: string;
};

type Props = {
  lists: { services: Service[]; owners: Owner[] };
  initial?: Interest;
  submitLabel: string;
  onSave: (d: InterestDraft) => Promise<void>;
  onCancel: () => void;
};

/** Add or edit one interest. Budget is typed in lakh and sent in rupees. */
export default function InterestForm({ lists, initial, submitLabel, onSave, onCancel }: Props) {
  const id = useId();
  const active = lists.services.filter((s) => s.active || s.id === initial?.serviceId);
  const [d, setD] = useState({
    serviceId: initial?.serviceId ?? active[0]?.id ?? 0,
    country: initial?.country ?? "",
    studyLevel: initial?.studyLevel ?? "",
    course: initial?.course ?? "",
    university: initial?.university ?? "",
    intake: initial?.intake ?? "",
    budgetLakh: initial?.budgetNpr != null ? String(initial.budgetNpr / 100000) : "",
    priority: initial?.priority ?? "normal",
    ownerId: initial?.ownerId ?? 0,
    nextFollowUp: initial?.nextFollowUp ?? "",
    notes: initial?.notes ?? "",
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const set = (k: keyof typeof d) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) =>
    setD((x) => ({ ...x, [k]: k === "serviceId" || k === "ownerId" ? Number(e.target.value) : e.target.value }));

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const lakh = d.budgetLakh.trim();
    if (lakh && !(Number(lakh) >= 0)) return setErrors({ budgetNpr: "Enter the budget in lakh, e.g. 25." });
    setSaving(true);
    setError("");
    setErrors({});
    try {
      const { budgetLakh, ...rest } = d;
      await onSave({ ...rest, budgetNpr: budgetLakh.trim() ? Math.round(Number(budgetLakh) * 100000) : -1 });
    } catch (err) {
      if (err instanceof AdminApiError && err.fields) setErrors(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
      setSaving(false);
    }
  }

  const f = (k: string) => ({ id: `${id}-${k}`, "aria-invalid": errors[k] ? true : undefined });
  const err = (k: string) => errors[k] && <span className="field-error">{errors[k]}</span>;

  return (
    <form className="in-form" onSubmit={submit} noValidate>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="in-form-grid">
        <div className="field">
          <label htmlFor={`${id}-serviceId`}>Service</label>
          <select {...f("serviceId")} value={d.serviceId} onChange={set("serviceId")}>
            {active.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
          {err("serviceId")}
        </div>
        <div className="field">
          <label htmlFor={`${id}-country`}>Country</label>
          <input {...f("country")} list={`${id}-countries`} value={d.country} onChange={set("country")} placeholder="e.g. Australia" />
          <datalist id={`${id}-countries`}>
            {interestCountries.map((c) => (
              <option key={c} value={c} />
            ))}
          </datalist>
          {err("country")}
        </div>
        <div className="field">
          <label htmlFor={`${id}-studyLevel`}>Study level</label>
          <select {...f("studyLevel")} value={d.studyLevel} onChange={set("studyLevel")}>
            <option value="">Not decided</option>
            {[...new Set([...studyLevels, d.studyLevel].filter(Boolean))].map((l) => (
              <option key={l}>{l}</option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={`${id}-course`}>Course or subject</label>
          <input {...f("course")} value={d.course} onChange={set("course")} placeholder="e.g. Information Technology" />
          {err("course")}
        </div>
        <div className="field">
          <label htmlFor={`${id}-university`}>University (optional)</label>
          <input {...f("university")} value={d.university} onChange={set("university")} />
          {err("university")}
        </div>
        <div className="field">
          <label htmlFor={`${id}-intake`}>Intake</label>
          <input {...f("intake")} type="month" value={d.intake} onChange={set("intake")} />
          {err("intake")}
        </div>
        <div className="field">
          <label htmlFor={`${id}-budget`}>Budget (NPR lakh, optional)</label>
          <input id={`${id}-budget`} inputMode="decimal" value={d.budgetLakh} onChange={set("budgetLakh")} placeholder="e.g. 25" aria-invalid={errors.budgetNpr ? true : undefined} />
          {err("budgetNpr")}
        </div>
        <div className="field">
          <label htmlFor={`${id}-priority`}>Priority</label>
          <select {...f("priority")} value={d.priority} onChange={set("priority")}>
            {priorities.map((p) => (
              <option key={p.value} value={p.value}>
                {p.label}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={`${id}-ownerId`}>Owner</label>
          <select {...f("ownerId")} value={d.ownerId} onChange={set("ownerId")}>
            <option value={0}>Nobody yet</option>
            {lists.owners.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
          {err("ownerId")}
        </div>
        <div className="field">
          <label htmlFor={`${id}-nextFollowUp`}>Next follow-up</label>
          <input {...f("nextFollowUp")} type="date" value={d.nextFollowUp} onChange={set("nextFollowUp")} />
          {err("nextFollowUp")}
        </div>
        <div className="field in-span">
          <label htmlFor={`${id}-notes`}>Notes (staff only)</label>
          <textarea {...f("notes")} rows={2} value={d.notes} onChange={set("notes")} />
          {err("notes")}
        </div>
      </div>
      <div className="in-actions">
        <button className="btn btn-primary btn-sm" disabled={saving || !d.serviceId}>
          {saving ? "Saving…" : submitLabel}
        </button>
        <button type="button" className="btn btn-sm btn-light" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}
