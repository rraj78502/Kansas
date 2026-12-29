"use client";

import { useEffect, useState } from "react";
import {
  AdminApiError,
  adminApi,
  automationStepText,
  automationWhen,
  sourceLabel,
  stageLabel,
  taskKindLabels,
  type AutomationConditions,
  type AutomationOptions,
  type AutomationStep,
  type AutomationStepType,
  type AutomationTrigger,
} from "@/lib/admin";

export type AutomationDraft = { name: string; trigger: AutomationTrigger; conditions: AutomationConditions; steps: AutomationStep[] };

const MAX_STEPS = 5;
const stepTitles: Record<AutomationStepType, string> = { assign: "Give it to staff", task: "Add a task", message: "Send a template" };
const placeholderHint = "{{first_name}}, {{full_name}}, {{country}}, {{course}}";

export function newStep(type: AutomationStepType): AutomationStep {
  if (type === "assign") return { type, staffIds: [] };
  if (type === "task") return { type, title: "Call {{first_name}}", kind: "call", priority: "normal", dueDays: 0, assigneeId: 0 };
  return { type, templateId: 0 };
}

/** The editor for one automation. onSave gets the draft and returns field errors, if any. */
export default function AutomationEditor({
  initial,
  options: o,
  onSave,
  onDirty,
  fresh = false,
}: {
  /** fresh: not saved yet, so there is something to save from the start. */
  fresh?: boolean;
  initial: AutomationDraft;
  options: AutomationOptions;
  onSave: (d: AutomationDraft) => Promise<Record<string, string> | null>;
  onDirty?: (dirty: boolean) => void;
}) {
  const [d, setD] = useState<AutomationDraft>(initial);
  const [countries, setCountries] = useState((initial.conditions.countries ?? []).join(", "));
  const [fields, setFields] = useState<Record<string, string>>({});
  const [count, setCount] = useState<number | null>(null);
  const [saving, setSaving] = useState(false);
  const [dirty, setDirtyState] = useState(fresh);

  const setDirty = (v: boolean) => {
    setDirtyState(v);
    onDirty?.(v);
  };
  const set = (patch: Partial<AutomationDraft>) => {
    setD((x) => ({ ...x, ...patch }));
    setDirty(true);
  };
  const setCond = (patch: Partial<AutomationConditions>) => set({ conditions: { ...d.conditions, ...patch } });
  const setStep = (i: number, patch: Partial<AutomationStep>) => set({ steps: d.steps.map((s, j) => (j === i ? { ...s, ...patch } : s)) });
  const toggle = <T,>(list: T[] | null, v: T) => ((list ?? []).includes(v) ? (list ?? []).filter((x) => x !== v) : [...(list ?? []), v]);
  const move = (i: number, by: number) => {
    const steps = [...d.steps];
    [steps[i], steps[i + by]] = [steps[i + by], steps[i]];
    set({ steps });
  };

  // How often it would have run lately, as the conditions change.
  useEffect(() => {
    const t = setTimeout(() => {
      adminApi<{ count: number }>("/automations/preview", { method: "POST", body: { trigger: d.trigger, conditions: d.conditions } })
        .then((r) => setCount(r.count))
        .catch(() => setCount(null));
    }, 400);
    return () => clearTimeout(t);
  }, [d.trigger, d.conditions]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setFields({});
    try {
      const errs = await onSave(d);
      if (errs) setFields(errs);
      else setDirty(false);
    } finally {
      setSaving(false);
    }
  }

  const hasAssign = d.steps.some((s) => s.type === "assign");
  const err = (k: string) => fields[k] && <span className="field-error">{fields[k]}</span>;
  const templateById = (id?: number) => o.templates.find((t) => t.id === id);
  return (
    <form onSubmit={save} noValidate>
      {Object.keys(fields).length > 0 && (
        <div className="alert alert-error" role="alert">
          {fields._ ?? "Please fix the highlighted parts."}
        </div>
      )}
      <section className="panel">
        <div className="field">
          <label htmlFor="au-name">Name (only staff see it)</label>
          <input id="au-name" value={d.name} maxLength={80} onChange={(e) => set({ name: e.target.value })} />
          {err("name")}
        </div>
      </section>

      <section className="panel">
        <h2>When</h2>
        <div className="seg" role="radiogroup" aria-label="What starts it">
          {(
            [
              ["new_enquiry", "A new enquiry comes in"],
              ["stage", "An application reaches a stage"],
            ] as [AutomationTrigger, string][]
          ).map(([v, label]) => (
            <button key={v} type="button" role="radio" aria-checked={d.trigger === v} className={d.trigger === v ? "on" : ""} onClick={() => set({ trigger: v })}>
              {label}
            </button>
          ))}
        </div>
        {err("trigger")}
        {d.trigger === "new_enquiry" ? (
          <div className="au-conds">
            <fieldset>
              <legend>Came from (none ticked = any)</legend>
              {o.sources.map((s) => (
                <label key={s} className="check-row">
                  <input type="checkbox" checked={(d.conditions.sources ?? []).includes(s)} onChange={() => setCond({ sources: toggle(d.conditions.sources, s) })} /> {sourceLabel(s)}
                </label>
              ))}
              {err("conditions.sources")}
            </fieldset>
            <div>
              {o.forms.length > 0 && (
                <div className="field">
                  <label htmlFor="au-form">Lead form</label>
                  <select id="au-form" value={d.conditions.formId} onChange={(e) => setCond({ formId: Number(e.target.value) })}>
                    <option value={0}>Any (or not a lead form)</option>
                    {o.forms.map((f) => (
                      <option key={f.id} value={f.id}>
                        {f.name}
                      </option>
                    ))}
                  </select>
                  {err("conditions.formId")}
                </div>
              )}
              <CountriesField value={countries} onChange={setCountries} onCommit={(list) => setCond({ countries: list })} label="Country they asked about" error={fields["conditions.countries"]} />
            </div>
          </div>
        ) : (
          <div className="au-conds">
            <fieldset>
              <legend>Stage (tick at least one)</legend>
              <div className="au-stage-grid">
                {o.stages.map((s) => (
                  <label key={s} className="check-row">
                    <input type="checkbox" checked={(d.conditions.stages ?? []).includes(s)} onChange={() => setCond({ stages: toggle(d.conditions.stages, s) })} /> {stageLabel(s)}
                  </label>
                ))}
              </div>
              {err("conditions.stages")}
              <p className="muted au-hint">Recording a visa decision moves the application to “Visa granted” or “Visa refused”.</p>
            </fieldset>
            <div>
              <CountriesField value={countries} onChange={setCountries} onCommit={(list) => setCond({ countries: list })} label="Country of the application" error={fields["conditions.countries"]} />
            </div>
          </div>
        )}
        {count !== null && (
          <p className="au-count" aria-live="polite">
            This would have run <strong>{count}</strong> {count === 1 ? "time" : "times"} in the last 30 days.{" "}
            <span className="muted">It only acts on what happens after it is switched on.</span>
          </p>
        )}
      </section>

      <section className="panel">
        <h2>Then</h2>
        {err("steps")}
        {d.steps.length === 0 && <p className="muted">Add the first step below.</p>}
        <ol className="au-steps">
          {d.steps.map((s, i) => {
            const k = `steps.${i}.`;
            const t = templateById(s.templateId);
            return (
              <li key={i} className="au-step">
                <div className="au-step-head">
                  <h3>
                    {i + 1}. {stepTitles[s.type]}
                  </h3>
                  <div className="au-step-tools">
                    <button type="button" className="btn btn-light btn-sm" disabled={i === 0} onClick={() => move(i, -1)} aria-label={`Move step ${i + 1} up`}>
                      ↑
                    </button>
                    <button type="button" className="btn btn-light btn-sm" disabled={i === d.steps.length - 1} onClick={() => move(i, 1)} aria-label={`Move step ${i + 1} down`}>
                      ↓
                    </button>
                    <button type="button" className="link-btn vp-del" onClick={() => set({ steps: d.steps.filter((_, j) => j !== i) })}>
                      Remove
                    </button>
                  </div>
                </div>
                {err(k + "type")}
                {s.type === "assign" && (
                  <fieldset>
                    <legend>Who (tick more than one and they take turns)</legend>
                    <div className="au-staff-grid">
                      {o.staff.map((u) => (
                        <label key={u.id} className="check-row">
                          <input type="checkbox" checked={(s.staffIds ?? []).includes(u.id)} onChange={() => setStep(i, { staffIds: toggle(s.staffIds ?? [], u.id) })} /> {u.name}
                          {u.note && <span className="muted"> · {u.note}</span>}
                        </label>
                      ))}
                    </div>
                    {err(k + "staffIds")}
                    <p className="muted au-hint">Only if nobody looks after it yet. Put this step first so the next steps know the owner.</p>
                  </fieldset>
                )}
                {s.type === "task" && (
                  <>
                    <div className="field">
                      <label htmlFor={`au-title-${i}`}>Task</label>
                      <input id={`au-title-${i}`} value={s.title ?? ""} maxLength={200} onChange={(e) => setStep(i, { title: e.target.value })} />
                      <span className="muted au-hint">You can use {placeholderHint}.</span>
                      {err(k + "title")}
                    </div>
                    <div className="au-task-row">
                      <div className="field">
                        <label htmlFor={`au-kind-${i}`}>Type</label>
                        <select id={`au-kind-${i}`} value={s.kind ?? "todo"} onChange={(e) => setStep(i, { kind: e.target.value as AutomationStep["kind"] })}>
                          {o.taskKinds.map((kd) => (
                            <option key={kd} value={kd}>
                              {taskKindLabels[kd]}
                            </option>
                          ))}
                        </select>
                      </div>
                      <div className="field">
                        <label htmlFor={`au-pri-${i}`}>Priority</label>
                        <select id={`au-pri-${i}`} value={s.priority ?? "normal"} onChange={(e) => setStep(i, { priority: e.target.value as AutomationStep["priority"] })}>
                          <option value="low">Low</option>
                          <option value="normal">Normal</option>
                          <option value="high">High</option>
                        </select>
                      </div>
                      <div className="field">
                        <label htmlFor={`au-due-${i}`}>Due after (days)</label>
                        <input id={`au-due-${i}`} type="number" min={0} max={60} value={s.dueDays ?? 0} onChange={(e) => setStep(i, { dueDays: Math.max(0, Math.min(60, Number(e.target.value) || 0)) })} />
                        {err(k + "dueDays")}
                      </div>
                      <div className="field">
                        <label htmlFor={`au-who-${i}`}>For</label>
                        <select id={`au-who-${i}`} value={s.assigneeId ?? 0} onChange={(e) => setStep(i, { assigneeId: Number(e.target.value) })}>
                          <option value={0}>Whoever looks after it</option>
                          {o.staff.map((u) => (
                            <option key={u.id} value={u.id}>
                              {u.name}
                            </option>
                          ))}
                        </select>
                        {err(k + "assigneeId")}
                      </div>
                    </div>
                  </>
                )}
                {s.type === "message" && (
                  <div className="field">
                    <label htmlFor={`au-tpl-${i}`}>Template</label>
                    <select id={`au-tpl-${i}`} value={s.templateId ?? 0} onChange={(e) => setStep(i, { templateId: Number(e.target.value) })}>
                      <option value={0}>Choose…</option>
                      {o.templates.map((tp) => (
                        <option key={tp.id} value={tp.id}>
                          {tp.name} ({tp.note === "sms" ? "SMS" : "email"})
                        </option>
                      ))}
                    </select>
                    {err(k + "templateId")}
                    <span className="muted au-hint">
                      Sent from the person who looks after it, or the office. Skipped if the same template went to them in the last 24 hours. Templates are edited under Messages.
                    </span>
                    {t && (t.note === "sms" ? !o.sms : !o.email) && <span className="au-warn">{t.note === "sms" ? "SMS" : "Email"} isn&apos;t set up yet: the message will wait.</span>}
                  </div>
                )}
              </li>
            );
          })}
        </ol>
        {d.steps.length < MAX_STEPS && (
          <div className="au-add" role="group" aria-label="Add a step">
            {!hasAssign && (
              <button type="button" className="btn btn-light btn-sm" onClick={() => set({ steps: [...d.steps, newStep("assign")] })}>
                + Give it to staff
              </button>
            )}
            <button type="button" className="btn btn-light btn-sm" onClick={() => set({ steps: [...d.steps, newStep("task")] })}>
              + Add a task
            </button>
            <button type="button" className="btn btn-light btn-sm" onClick={() => set({ steps: [...d.steps, newStep("message")] })}>
              + Send a template
            </button>
          </div>
        )}
      </section>

      <section className="panel au-summary">
        <h2>In plain words</h2>
        <p>{automationWhen(d.trigger, d.conditions, o)}:</p>
        {d.steps.length > 0 ? (
          <ol>
            {d.steps.map((s, i) => (
              <li key={i}>{automationStepText(s, o)}</li>
            ))}
          </ol>
        ) : (
          <p className="muted">No steps yet.</p>
        )}
        <p className="muted">Each enquiry or application is handled once by this automation, within about half a minute.</p>
        <div className="panel-foot">
          <button className="btn btn-primary" type="submit" disabled={saving}>
            {saving ? "Saving…" : dirty ? "Save" : "Saved"}
          </button>
        </div>
      </section>
    </form>
  );
}

function CountriesField({ value, onChange, onCommit, label, error }: { value: string; onChange: (v: string) => void; onCommit: (list: string[]) => void; label: string; error?: string }) {
  const commit = (v: string) =>
    onCommit(
      v
        .split(",")
        .map((x) => x.trim())
        .filter(Boolean),
    );
  return (
    <div className="field">
      <label htmlFor="au-countries">{label}</label>
      <input
        id="au-countries"
        value={value}
        placeholder="Any, or e.g. Australia, UK"
        onChange={(e) => {
          onChange(e.target.value);
          commit(e.target.value);
        }}
      />
      <span className="muted au-hint">Separate with commas. UK, USA and the like match their full names.</span>
      {error && <span className="field-error">{error}</span>}
    </div>
  );
}

/** saveErrors turns a failed save into field errors (or a general one). */
export function saveErrors(e: unknown): Record<string, string> {
  if (e instanceof AdminApiError && Object.keys(e.fields).length) return e.fields;
  return { _: e instanceof Error ? e.message : "Couldn't save." };
}
