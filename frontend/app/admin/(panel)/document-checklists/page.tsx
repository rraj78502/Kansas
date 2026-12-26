"use client";

import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import { useInterestLists } from "@/components/admin/interests/InterestsPanel";
import { AdminApiError, adminApi, can, stageLabel, type DocChecklist, type DocChecklistItem, type DocumentType } from "@/lib/admin";
import { shortDay } from "@/lib/departure";

const blank: DocChecklist = { id: 0, country: "", serviceId: null, serviceName: "", name: "", sourceUrl: "", checkedOn: null, active: false, updatedAt: "", items: [] };

export default function DocumentChecklistsPage() {
  const { user } = useAdmin();
  const edit = can(user, "settings.manage");
  const lists = useInterestLists();
  const [items, setItems] = useState<DocChecklist[] | null>(null);
  const [stages, setStages] = useState<string[]>([]);
  const [types, setTypes] = useState<DocumentType[]>([]);
  const [form, setForm] = useState<DocChecklist | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<DocChecklist | null>(null);

  const load = () =>
    adminApi<{ items: DocChecklist[]; stages: string[] }>("/document-checklists")
      .then((d) => (setItems(d.items), setStages(d.stages)))
      .catch((e) => setError(e.message));
  useEffect(() => {
    void load();
    adminApi<{ items: DocumentType[] }>("/document-types")
      .then((d) => setTypes(d.items))
      .catch(() => {});
  }, []);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!form) return;
    setSaving(true);
    setFields({});
    setError("");
    try {
      await adminApi(form.id ? `/document-checklists/${form.id}` : "/document-checklists", { method: form.id ? "PUT" : "POST", body: form });
      setForm(null);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  const setItem = (i: number, patch: Partial<DocChecklistItem>) =>
    setForm((f) => (f ? { ...f, items: f.items.map((x, j) => (j === i ? { ...x, ...patch } : x)) } : f));
  const moveItem = (i: number, by: number) =>
    setForm((f) => {
      if (!f || i + by < 0 || i + by >= f.items.length) return f;
      const items = [...f.items];
      [items[i], items[i + by]] = [items[i + by], items[i]];
      return { ...f, items };
    });
  const unused = form ? types.filter((t) => t.active && !form.items.some((i) => i.typeId === t.id)) : [];

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Document checklists</h1>
          <p>
            Which documents each country needs, and at which stage. Write them from the official page and add its link. While a list is switched on,
            an application can&apos;t move past a stage until its required documents are approved or marked not needed.
          </p>
        </div>
        {edit && (
          <button className="btn btn-primary" onClick={() => (setFields({}), setForm({ ...blank, items: [] }))}>
            New checklist
          </button>
        )}
      </div>
      {error && !form && <div className="alert alert-error">{error}</div>}

      {form && (
        <form className="panel" onSubmit={save}>
          <h2>{form.id ? `Edit: ${form.name}` : "New checklist"}</h2>
          {error && <div className="alert alert-error">{error}</div>}
          <div className="form-row">
            <div className="field">
              <label htmlFor="dc-name">Name</label>
              <input id="dc-name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="UK Student visa" />
              {fields.name && <span className="field-error">{fields.name}</span>}
            </div>
            <div className="field">
              <label htmlFor="dc-country">Country</label>
              <input id="dc-country" value={form.country} onChange={(e) => setForm({ ...form, country: e.target.value })} list="dc-countries" />
              <datalist id="dc-countries">
                {["United Kingdom", "Australia", "USA", "Canada", "New Zealand"].map((c) => (
                  <option key={c} value={c} />
                ))}
              </datalist>
              {fields.country && <span className="field-error">{fields.country}</span>}
            </div>
            <div className="field">
              <label htmlFor="dc-service">Service</label>
              <select id="dc-service" value={form.serviceId ?? 0} onChange={(e) => setForm({ ...form, serviceId: Number(e.target.value) || null })}>
                <option value={0}>Any service</option>
                {lists?.services.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div className="form-row">
            <div className="field">
              <label htmlFor="dc-src">Official source (https://)</label>
              <input id="dc-src" value={form.sourceUrl} onChange={(e) => setForm({ ...form, sourceUrl: e.target.value })} />
              {fields.sourceUrl && <span className="field-error">{fields.sourceUrl}</span>}
            </div>
            <div className="field" style={{ maxWidth: 200 }}>
              <label htmlFor="dc-checked">Checked on</label>
              <input id="dc-checked" type="date" value={form.checkedOn ?? ""} onChange={(e) => setForm({ ...form, checkedOn: e.target.value || null })} />
            </div>
          </div>

          <h3 className="dc-h">Documents</h3>
          {fields.items && <span className="field-error">{fields.items}</span>}
          <div className="table-wrap">
            <table className="dc-items">
              <thead>
                <tr>
                  <th>Document</th>
                  <th>Collected during</th>
                  <th>Required</th>
                  <th>Note for the student</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {form.items.map((it, i) => (
                  <tr key={it.typeId}>
                    <td>{types.find((t) => t.id === it.typeId)?.name ?? it.typeName}</td>
                    <td>
                      <select aria-label="Stage" value={it.stage} onChange={(e) => setItem(i, { stage: e.target.value })}>
                        {stages.map((s) => (
                          <option key={s} value={s}>
                            {stageLabel(s)}
                          </option>
                        ))}
                      </select>
                    </td>
                    <td>
                      <input type="checkbox" aria-label="Required" checked={it.required} onChange={(e) => setItem(i, { required: e.target.checked })} />
                    </td>
                    <td>
                      <input aria-label="Note" value={it.note} onChange={(e) => setItem(i, { note: e.target.value })} />
                    </td>
                    <td className="actions">
                      <button type="button" className="btn btn-sm btn-light" aria-label="Move up" onClick={() => moveItem(i, -1)}>
                        <Icon name="up" size={14} />
                      </button>
                      <button type="button" className="btn btn-sm btn-light" aria-label="Move down" onClick={() => moveItem(i, 1)}>
                        <Icon name="down" size={14} />
                      </button>
                      <button type="button" className="btn btn-sm btn-light" onClick={() => setForm({ ...form, items: form.items.filter((_, j) => j !== i) })}>
                        Remove
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {unused.length > 0 && (
            <select
              aria-label="Add a document"
              value=""
              onChange={(e) => {
                const t = types.find((x) => x.id === Number(e.target.value));
                if (t) setForm({ ...form, items: [...form.items, { typeId: t.id, typeName: t.name, stage: "documents", required: true, note: "", sort: 0 }] });
              }}
              style={{ marginTop: "0.5rem" }}
            >
              <option value="">Add a document…</option>
              {unused.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
          )}
          <label className="check-row" style={{ marginTop: "1rem" }}>
            <input type="checkbox" checked={form.active} onChange={(e) => setForm({ ...form, active: e.target.checked })} /> Switched on: applications to{" "}
            {form.country || "this country"} need these documents
          </label>
          <div style={{ display: "flex", gap: "0.5rem", marginTop: "0.75rem" }}>
            <button className="btn btn-primary" disabled={saving}>
              {saving ? "Saving…" : "Save"}
            </button>
            <button type="button" className="btn btn-light" onClick={() => (setForm(null), setError(""))}>
              Cancel
            </button>
          </div>
        </form>
      )}

      {!items ? (
        <div className="loading">Loading…</div>
      ) : (
        items.map((c) => (
          <section key={c.id} className="panel">
            <div className="dp-gsec-head">
              <h2 style={{ margin: 0 }}>
                {c.name} {c.serviceName && <small className="muted">· {c.serviceName}</small>}
              </h2>
              <span>
                {c.active ? <span className="pill-ok">On</span> : <span className="pill-warn">Off: not enforced</span>}
                {edit && (
                  <>
                    <button className="btn btn-sm btn-light" onClick={() => (setFields({}), setError(""), setForm(structuredClone(c)))}>
                      Edit
                    </button>
                    <button className="btn btn-sm btn-light" onClick={() => setDeleting(c)}>
                      Delete
                    </button>
                  </>
                )}
              </span>
            </div>
            <p className="muted">
              {c.country}
              {c.sourceUrl && (
                <>
                  {" · "}
                  <a href={c.sourceUrl} target="_blank" rel="noopener noreferrer">
                    official source
                  </a>
                </>
              )}
              {c.checkedOn && ` · checked ${shortDay(c.checkedOn)}`}
            </p>
            {stages
              .filter((s) => c.items.some((i) => i.stage === s))
              .map((s) => (
                <div key={s} className="dc-stage">
                  <strong>{stageLabel(s)}:</strong>{" "}
                  {c.items
                    .filter((i) => i.stage === s)
                    .map((i) => (i.required ? i.typeName : `${i.typeName} (optional)`))
                    .join(", ")}
                </div>
              ))}
          </section>
        ))
      )}

      {deleting && (
        <ConfirmDialog
          title="Delete this checklist?"
          message={`“${deleting.name}” will be removed. Applications to ${deleting.country} won't require any documents until there's another checklist. Uploaded files are kept.`}
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            await adminApi(`/document-checklists/${deleting.id}`, { method: "DELETE" });
            setDeleting(null);
            await load();
          }}
        />
      )}
    </>
  );
}
