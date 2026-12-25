"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import SharePanel from "@/components/admin/forms/SharePanel";
import LeadFormView from "@/components/forms/LeadFormView";
import Icon from "@/components/Icon";
import { AdminApiError, adminApi } from "@/lib/admin";
import {
  choiceTypes,
  cleanTag,
  columnKeys,
  fieldTypes,
  keyFromLabel,
  slugFromName,
  type FieldPreset,
  type FieldType,
  type FormField,
  type LeadForm,
} from "@/lib/forms";

type Draft = Pick<LeadForm, "slug" | "name" | "title" | "intro" | "submitLabel" | "successMessage" | "defaultSource" | "active"> & {
  // autoKey: added in this session and not saved yet, so its key follows its label.
  fields: (FormField & { optionsText?: string; autoKey?: boolean })[];
};

const starter: Draft = {
  slug: "",
  name: "",
  title: "",
  intro: "",
  submitLabel: "Submit",
  successMessage: "Thank you! A counsellor will contact you soon.",
  defaultSource: "",
  active: true,
  fields: [
    { key: "name", type: "text", label: "Full name", required: true },
    { key: "phone", type: "phone", label: "Phone number", required: true },
    { key: "email", type: "email", label: "Email", required: false },
  ],
};

const locked = (key: string) => key === "name" || key === "phone";

export default function LeadFormEditor() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const isNew = id === "new";
  const [saved, setSaved] = useState<LeadForm | null>(null);
  const [draft, setDraft] = useState<Draft | null>(isNew ? starter : null);
  const [presets, setPresets] = useState<FieldPreset[]>([]);
  const [slugTouched, setSlugTouched] = useState(!isNew);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (isNew) {
      adminApi<{ presets: FieldPreset[] }>("/forms")
        .then((r) => setPresets(r.presets))
        .catch(() => {});
      return;
    }
    adminApi<{ form: LeadForm; presets: FieldPreset[] }>(`/forms/${id}`)
      .then((r) => {
        setSaved(r.form);
        setPresets(r.presets);
        setDraft({ ...r.form, fields: r.form.fields.map((f) => ({ ...f, optionsText: (f.options ?? []).join("\n") })) });
      })
      .catch((e) => setError(e.message));
  }, [id, isNew]);

  const presetOptions = useMemo(() => Object.fromEntries(presets.map((p) => [p.key, p.options ?? []])), [presets]);

  // The preview shows choices as visitors will see them.
  const preview = useMemo(
    () =>
      draft && {
        slug: draft.slug || "preview",
        title: draft.title || draft.name || "Untitled form",
        intro: draft.intro,
        submitLabel: draft.submitLabel || "Submit",
        successMessage: draft.successMessage,
        fields: draft.fields.map((f) => ({
          ...f,
          options: f.preset ? presetOptions[f.preset] : (f.optionsText ?? "").split("\n").map((o) => o.trim()).filter(Boolean),
        })),
      },
    [draft, presetOptions],
  );

  if (!draft || !preview) {
    return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;
  }

  const update = (patch: Partial<Draft>) => setDraft((d) => d && { ...d, ...patch });
  const setField = (i: number, patch: Partial<Draft["fields"][number]>) =>
    setDraft((d) => d && { ...d, fields: d.fields.map((f, j) => (j === i ? { ...f, ...patch } : f)) });
  const move = (i: number, by: number) =>
    setDraft((d) => {
      if (!d) return d;
      const j = i + by;
      if (j < 0 || j >= d.fields.length) return d;
      const fields = [...d.fields];
      [fields[i], fields[j]] = [fields[j], fields[i]];
      return { ...d, fields };
    });
  const removeField = (i: number) => setDraft((d) => d && { ...d, fields: d.fields.filter((_, j) => j !== i) });
  const taken = draft.fields.map((f) => f.key);

  function addPreset(p: FieldPreset) {
    const key = p.key === "country" || p.key === "course" ? (taken.includes(p.key) ? keyFromLabel(p.label, taken) : p.key) : keyFromLabel(p.label, taken);
    update({ fields: [...draft!.fields, { key, type: p.type, label: p.label, required: false, preset: p.options ? p.key : undefined }] });
  }
  function addColumn(key: string, type: FieldType, label: string) {
    update({ fields: [...draft!.fields, { key, type, label, required: false }] });
  }
  function addCustom(type: FieldType) {
    const label = type === "consent" ? "I agree to be contacted by Kansas Study Consulting" : "New question";
    update({
      fields: [
        ...draft!.fields,
        {
          key: keyFromLabel(label, taken),
          type,
          label,
          required: type === "consent",
          optionsText: choiceTypes.includes(type) ? "Option 1\nOption 2" : undefined,
          autoKey: true,
        },
      ],
    });
  }

  async function save(e?: React.FormEvent) {
    e?.preventDefault();
    if (!draft) return;
    setBusy(true);
    setErrors({});
    setError("");
    setNotice("");
    const body = {
      ...draft,
      fields: draft.fields.map(({ optionsText, autoKey: _auto, ...f }) => ({
        ...f,
        options: choiceTypes.includes(f.type) && !f.preset ? (optionsText ?? "").split("\n").map((o) => o.trim()).filter(Boolean) : undefined,
      })),
    };
    try {
      const r = await adminApi<{ form: LeadForm }>(isNew ? "/forms" : `/forms/${id}`, { method: isNew ? "POST" : "PUT", body });
      if (isNew) {
        router.replace(`/admin/lead-forms/${r.form.id}`);
        return;
      }
      setSaved(r.form);
      setDraft({ ...r.form, fields: r.form.fields.map((f) => ({ ...f, optionsText: (f.options ?? []).join("\n") })) });
      setNotice("Saved.");
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) {
        setErrors(err.fields);
        setError("Please fix the items marked below.");
      } else setError(err instanceof Error ? err.message : "Couldn't save the form.");
    } finally {
      setBusy(false);
    }
  }

  const has = (k: string) => taken.includes(k);
  const presetUsed = (k: string) => draft.fields.some((f) => f.preset === k || f.key === k);

  return (
    <>
      <div className="admin-head">
        <div>
          <p className="crumbs">
            <Link href="/admin/lead-forms">Lead forms</Link> /
          </p>
          <h1>{isNew ? "New form" : draft.name || "Form"}</h1>
        </div>
        <div className="row-actions">
          {saved?.active && (
            <a className="btn btn-light" href={`/f/${saved.slug}`} target="_blank" rel="noopener noreferrer">
              <Icon name="external" size={16} /> Open form
            </a>
          )}
          <button className="btn btn-primary" onClick={() => save()} disabled={busy}>
            {busy ? "Saving…" : isNew ? "Create form" : "Save changes"}
          </button>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {notice && <div className="alert alert-ok">{notice}</div>}

      <div className="lf-editor">
        <form className="lf-editor-main" onSubmit={save} noValidate>
          <section className="panel">
            <h2>Settings</h2>
            <div className="lf-grid">
              <div className="field">
                <label htmlFor="lf-name">Name (staff only)</label>
                <input
                  id="lf-name"
                  value={draft.name}
                  maxLength={120}
                  placeholder="e.g. Seminar – Bhaktapur, Jan 2027"
                  onChange={(e) => update({ name: e.target.value, ...(slugTouched ? {} : { slug: slugFromName(e.target.value) }) })}
                />
                <p className="field-error">{errors.name}</p>
              </div>
              <div className="field">
                <label htmlFor="lf-slug">Link</label>
                <div className="lf-slug">
                  <span>/f/</span>
                  <input
                    id="lf-slug"
                    value={draft.slug}
                    maxLength={61}
                    onChange={(e) => {
                      setSlugTouched(true);
                      update({ slug: e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "") });
                    }}
                  />
                </div>
                <p className="field-error">{errors.slug}</p>
                {!isNew && saved && saved.slug !== draft.slug && <p className="lf-warn">Changing the link breaks QR codes and links already shared.</p>}
              </div>
              <div className="field lf-span">
                <label htmlFor="lf-title">Title (shown to visitors)</label>
                <input id="lf-title" value={draft.title} maxLength={160} placeholder={draft.name || "e.g. Free study abroad counselling"} onChange={(e) => update({ title: e.target.value })} />
              </div>
              <div className="field lf-span">
                <label htmlFor="lf-intro">Introduction</label>
                <textarea id="lf-intro" rows={2} value={draft.intro} maxLength={1000} onChange={(e) => update({ intro: e.target.value })} />
              </div>
              <div className="field">
                <label htmlFor="lf-submit">Button text</label>
                <input id="lf-submit" value={draft.submitLabel} maxLength={40} onChange={(e) => update({ submitLabel: e.target.value })} />
              </div>
              <div className="field">
                <label htmlFor="lf-src">Default source</label>
                <input
                  id="lf-src"
                  value={draft.defaultSource}
                  maxLength={80}
                  placeholder="e.g. seminar"
                  onChange={(e) => update({ defaultSource: e.target.value })}
                  onBlur={(e) => update({ defaultSource: cleanTag(e.target.value) })}
                />
                <p className="lf-help">Used when the link has no source of its own.</p>
              </div>
              <div className="field lf-span">
                <label htmlFor="lf-thanks">Thank-you message</label>
                <input id="lf-thanks" value={draft.successMessage} maxLength={500} onChange={(e) => update({ successMessage: e.target.value })} />
              </div>
              <label className="check lf-span">
                <input type="checkbox" checked={draft.active} onChange={(e) => update({ active: e.target.checked })} />
                <span>Form is on (visitors can fill it in)</span>
              </label>
            </div>
          </section>

          <section className="panel">
            <h2>Questions</h2>
            <p className="panel-desc">Name and phone are always asked, so counsellors can call back. Drag-free: use the arrows to reorder.</p>
            <p className="field-error">{errors.fields}</p>
            <ol className="lf-qs">
              {draft.fields.map((f, i) => {
                const fixedType = locked(f.key) || (columnKeys[f.key] ?? "") !== "" || !!f.preset;
                return (
                  <li key={i} className="lf-q">
                    <div className="lf-q-head">
                      <span className="lf-q-num">{i + 1}</span>
                      <input
                        aria-label={`Question ${i + 1} label`}
                        className="lf-q-label"
                        value={f.label}
                        maxLength={120}
                        onChange={(e) =>
                          setField(i, f.autoKey ? { label: e.target.value, key: keyFromLabel(e.target.value, taken.filter((_, j) => j !== i)) } : { label: e.target.value })
                        }
                      />
                      <select
                        aria-label={`Question ${i + 1} type`}
                        value={f.type}
                        disabled={fixedType}
                        onChange={(e) => {
                          const type = e.target.value as FieldType;
                          setField(i, { type, optionsText: choiceTypes.includes(type) ? f.optionsText || "Option 1\nOption 2" : f.optionsText });
                        }}
                      >
                        {fieldTypes.map((t) => (
                          <option key={t.value} value={t.value}>
                            {t.label}
                          </option>
                        ))}
                      </select>
                      <label className="check lf-q-req">
                        <input type="checkbox" checked={f.required} disabled={locked(f.key)} onChange={(e) => setField(i, { required: e.target.checked })} />
                        <span>Required</span>
                      </label>
                      <div className="lf-q-tools">
                        <button type="button" className="icon-btn" aria-label="Move up" disabled={i === 0} onClick={() => move(i, -1)}>
                          <Icon name="up" size={16} />
                        </button>
                        <button type="button" className="icon-btn" aria-label="Move down" disabled={i === draft.fields.length - 1} onClick={() => move(i, 1)}>
                          <Icon name="down" size={16} />
                        </button>
                        <button type="button" className="icon-btn danger" aria-label="Remove question" disabled={locked(f.key)} onClick={() => removeField(i)}>
                          <Icon name="x" size={16} />
                        </button>
                      </div>
                    </div>
                    {choiceTypes.includes(f.type) &&
                      (f.preset ? (
                        <p className="lf-help">Ready-made choices: {(presetOptions[f.preset] ?? []).join(" · ")}</p>
                      ) : (
                        <div className="field">
                          <label htmlFor={`lf-opt-${i}`}>Choices, one per line</label>
                          <textarea id={`lf-opt-${i}`} rows={3} value={f.optionsText ?? ""} onChange={(e) => setField(i, { optionsText: e.target.value })} />
                        </div>
                      ))}
                    {!["select", "radio", "checkboxes", "consent"].includes(f.type) && (
                      <div className="lf-q-extra">
                        <input
                          aria-label={`Question ${i + 1} placeholder`}
                          placeholder="Hint inside the box (optional)"
                          value={f.placeholder ?? ""}
                          maxLength={120}
                          onChange={(e) => setField(i, { placeholder: e.target.value })}
                        />
                        <input aria-label={`Question ${i + 1} help text`} placeholder="Help text under the box (optional)" value={f.help ?? ""} maxLength={300} onChange={(e) => setField(i, { help: e.target.value })} />
                      </div>
                    )}
                    <p className="field-error">{errors[`fields.${i}`]}</p>
                  </li>
                );
              })}
            </ol>
            <div className="lf-add">
              <span>Add:</span>
              {!has("email") && (
                <button type="button" className="chip" onClick={() => addColumn("email", "email", "Email")}>
                  + Email
                </button>
              )}
              {presets.map((p) =>
                presetUsed(p.key) ? null : (
                  <button key={p.key} type="button" className="chip" onClick={() => addPreset(p)}>
                    + {p.label}
                  </button>
                ),
              )}
              {!has("message") && (
                <button type="button" className="chip" onClick={() => addColumn("message", "textarea", "Your message")}>
                  + Message
                </button>
              )}
              <select
                aria-label="Add your own question"
                value=""
                onChange={(e) => {
                  if (e.target.value) addCustom(e.target.value as FieldType);
                }}
              >
                <option value="">+ Your own question…</option>
                {fieldTypes.map((t) => (
                  <option key={t.value} value={t.value}>
                    {t.label}
                  </option>
                ))}
              </select>
            </div>
          </section>
        </form>

        <aside className="lf-editor-side">
          {saved ? (
            <SharePanel form={saved} />
          ) : (
            <section className="panel">
              <h2>Share</h2>
              <p className="muted">Create the form to get its link, QR code and embed code.</p>
            </section>
          )}
          <section className="panel">
            <h2>Preview</h2>
            <div className="lf-preview">
              <h3>{preview.title}</h3>
              {preview.intro && <p className="lf-intro">{preview.intro}</p>}
              <LeadFormView form={preview} mode="preview" />
            </div>
          </section>
        </aside>
      </div>
    </>
  );
}
