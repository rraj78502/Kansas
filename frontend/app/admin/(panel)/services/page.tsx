"use client";

import { useEffect, useState } from "react";
import { AdminApiError, adminApi, formatNpr, serviceCategories, type Service } from "@/lib/admin";

const blank: Service = { id: 0, name: "", category: "visa", description: "", public: true, active: true, sort: 0, feeNpr: null };

/** The services Kansas offers. Public ones appear on website forms; archived ones can't be chosen for new interests. */
export default function ServicesPage() {
  const [items, setItems] = useState<Service[] | null>(null);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<Service | null>(null);

  const load = () =>
    adminApi<{ items: Service[] }>("/services")
      .then((r) => setItems(r.items))
      .catch((e) => setError(e.message));
  useEffect(() => void load(), []);

  async function quick(s: Service, change: Partial<Service>) {
    try {
      await adminApi(`/services/${s.id}`, { method: "PUT", body: { ...s, ...change } });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't save.");
    }
  }

  async function move(i: number, dir: -1 | 1) {
    if (!items) return;
    const list = [...items];
    const j = i + dir;
    [list[i], list[j]] = [list[j], list[i]];
    try {
      await Promise.all(
        list.map((s, n) => (s.sort === (n + 1) * 10 ? null : adminApi(`/services/${s.id}`, { method: "PUT", body: { ...s, sort: (n + 1) * 10 } }))),
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't reorder.");
    }
    load();
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Services</h1>
          <p>What you offer. Public services are the choices on the website forms and the lead form “What can we help you with?” question.</p>
        </div>
        {!editing && (
          <button className="btn btn-primary" onClick={() => setEditing({ ...blank, sort: ((items?.length ?? 0) + 1) * 10 })}>
            Add service
          </button>
        )}
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {editing && <ServiceEditor initial={editing} onDone={() => (setEditing(null), load())} />}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Order</th>
              <th>Service</th>
              <th>Category</th>
              <th>Our fee</th>
              <th>On website</th>
              <th>Status</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr>
                <td colSpan={7} className="empty">
                  Loading…
                </td>
              </tr>
            ) : (
              items.map((s, i) => (
                <tr key={s.id} className={s.active ? "" : "muted"}>
                  <td style={{ whiteSpace: "nowrap" }}>
                    <button className="btn btn-sm btn-light" aria-label={`Move ${s.name} up`} disabled={i === 0} onClick={() => move(i, -1)}>
                      ↑
                    </button>{" "}
                    <button className="btn btn-sm btn-light" aria-label={`Move ${s.name} down`} disabled={i === items.length - 1} onClick={() => move(i, 1)}>
                      ↓
                    </button>
                  </td>
                  <td>
                    <strong>{s.name}</strong>
                    {s.description && <span className="sub">{s.description}</span>}
                  </td>
                  <td>{serviceCategories[s.category] ?? s.category}</td>
                  <td>{s.feeNpr != null ? formatNpr(s.feeNpr) : <span className="muted">Not set</span>}</td>
                  <td>
                    <label className="check">
                      <input type="checkbox" checked={s.public} onChange={(e) => quick(s, { public: e.target.checked })} /> {s.public ? "Shown" : "Hidden"}
                    </label>
                  </td>
                  <td>{s.active ? <span className="pill-ok">Active</span> : <span className="tag">Archived</span>}</td>
                  <td style={{ whiteSpace: "nowrap", textAlign: "right" }}>
                    <button className="btn btn-sm btn-light" onClick={() => setEditing(s)}>
                      Edit
                    </button>{" "}
                    <button className="btn btn-sm btn-light" onClick={() => quick(s, { active: !s.active })}>
                      {s.active ? "Archive" : "Restore"}
                    </button>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      <p className="muted" style={{ marginTop: "1rem" }}>
        Archiving keeps a service on existing interests and applications but stops it being chosen for new ones.
      </p>
    </>
  );
}

function ServiceEditor({ initial, onDone }: { initial: Service; onDone: () => void }) {
  const [s, setS] = useState(initial);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError("");
    setFields({});
    try {
      await adminApi(s.id ? `/services/${s.id}` : "/services", { method: s.id ? "PUT" : "POST", body: s });
      onDone();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
      setSaving(false);
    }
  }

  return (
    <form className="panel" onSubmit={save} style={{ marginBottom: "1rem" }}>
      <h2>{s.id ? `Edit ${initial.name}` : "New service"}</h2>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="form-row">
        <div className="field">
          <label htmlFor="sv-name">Name</label>
          <input id="sv-name" value={s.name} onChange={(e) => setS({ ...s, name: e.target.value })} aria-invalid={fields.name ? true : undefined} autoFocus />
          {fields.name && <span className="field-error">{fields.name}</span>}
        </div>
        <div className="field">
          <label htmlFor="sv-cat">Category</label>
          <select id="sv-cat" value={s.category} onChange={(e) => setS({ ...s, category: e.target.value })}>
            {Object.entries(serviceCategories).map(([v, l]) => (
              <option key={v} value={v}>
                {l}
              </option>
            ))}
          </select>
        </div>
      </div>
      <div className="field">
        <label htmlFor="sv-fee">Our fee (NPR)</label>
        <input
          id="sv-fee"
          type="number"
          min={0}
          step={500}
          inputMode="numeric"
          value={s.feeNpr ?? ""}
          onChange={(e) => setS({ ...s, feeNpr: e.target.value === "" ? null : Number(e.target.value) })}
          aria-invalid={fields.feeNpr ? true : undefined}
          aria-describedby="sv-fee-help"
        />
        <span className="hint" id="sv-fee-help">
          What Kansas charges for this service. Quotes fill it in automatically; leave blank if it depends on the case.
        </span>
        {fields.feeNpr && <span className="field-error">{fields.feeNpr}</span>}
      </div>
      <div className="field">
        <label htmlFor="sv-desc">Description (staff only)</label>
        <input id="sv-desc" value={s.description} onChange={(e) => setS({ ...s, description: e.target.value })} />
        {fields.description && <span className="field-error">{fields.description}</span>}
      </div>
      <label className="check">
        <input type="checkbox" checked={s.public} onChange={(e) => setS({ ...s, public: e.target.checked })} /> Show on website forms
      </label>
      <div style={{ display: "flex", gap: "0.5rem", marginTop: "1rem" }}>
        <button className="btn btn-primary" disabled={saving}>
          {saving ? "Saving…" : "Save"}
        </button>
        <button type="button" className="btn btn-light" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}
