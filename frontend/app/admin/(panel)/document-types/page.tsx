"use client";

import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, can, type DocumentType } from "@/lib/admin";

const blank: DocumentType = { id: 0, key: "", name: "", help: "", maxFiles: 3, active: true, sort: 500 };
const slug = (s: string) =>
  s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_|_$/g, "")
    .slice(0, 40);

export default function DocumentTypesPage() {
  const { user } = useAdmin();
  const edit = can(user, "settings.manage");
  const [items, setItems] = useState<DocumentType[] | null>(null);
  const [form, setForm] = useState<DocumentType | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  const load = () =>
    adminApi<{ items: DocumentType[] }>("/document-types")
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
      await adminApi(form.id ? `/document-types/${form.id}` : "/document-types", { method: form.id ? "PUT" : "POST", body: form });
      setForm(null);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Document types</h1>
          <p>The documents students can upload. Checklists say which ones each country needs, and when.</p>
        </div>
        {edit && (
          <button className="btn btn-primary" onClick={() => (setFields({}), setForm({ ...blank }))}>
            Add a type
          </button>
        )}
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      {form && (
        <form className="panel" onSubmit={save}>
          <h2>{form.id ? `Edit: ${form.name}` : "New document type"}</h2>
          <div className="form-row">
            <div className="field">
              <label htmlFor="dt-name">Name</label>
              <input id="dt-name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value, key: form.id ? form.key : slug(e.target.value) })} />
              {fields.name && <span className="field-error">{fields.name}</span>}
            </div>
            <div className="field">
              <label htmlFor="dt-key">Key</label>
              <input id="dt-key" value={form.key} disabled={!!form.id} onChange={(e) => setForm({ ...form, key: e.target.value })} />
              {fields.key && <span className="field-error">{fields.key}</span>}
            </div>
          </div>
          <div className="field">
            <label htmlFor="dt-help">What to upload (students see this)</label>
            <input id="dt-help" value={form.help} onChange={(e) => setForm({ ...form, help: e.target.value })} />
          </div>
          <div className="form-row">
            <div className="field">
              <label htmlFor="dt-max">Most files</label>
              <input id="dt-max" type="number" min={1} max={10} value={form.maxFiles} onChange={(e) => setForm({ ...form, maxFiles: Number(e.target.value) })} />
              {fields.maxFiles && <span className="field-error">{fields.maxFiles}</span>}
            </div>
            <div className="field">
              <label htmlFor="dt-sort">Order</label>
              <input id="dt-sort" type="number" value={form.sort} onChange={(e) => setForm({ ...form, sort: Number(e.target.value) })} />
            </div>
          </div>
          <label className="check-row">
            <input type="checkbox" checked={form.active} onChange={(e) => setForm({ ...form, active: e.target.checked })} /> In use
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

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Document</th>
              <th>What to upload</th>
              <th className="num">Files</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr>
                <td colSpan={4} className="empty">
                  Loading…
                </td>
              </tr>
            ) : (
              items.map((t) => (
                <tr key={t.id} className={t.active ? undefined : "dp-past"}>
                  <td>
                    <strong>{t.name}</strong>
                    {!t.active && <span className="sub">Not in use</span>}
                  </td>
                  <td className="muted">{t.help}</td>
                  <td className="num">{t.maxFiles}</td>
                  <td className="actions">
                    {edit && (
                      <button className="btn btn-sm btn-light" onClick={() => (setFields({}), setForm({ ...t }))}>
                        Edit
                      </button>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}
