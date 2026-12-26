"use client";

import { useEffect, useMemo, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import ItemsEditor from "@/components/admin/quotes/ItemsEditor";
import {
  AdminApiError,
  adminApi,
  can,
  quoteCurrencies,
  quoteKindLabels,
  type ExchangeRate,
  type QuoteTemplate,
  type Service,
} from "@/lib/admin";

const blank: QuoteTemplate = {
  id: 0,
  name: "",
  serviceId: null,
  serviceName: "",
  country: "",
  studyLevel: "",
  intro: "",
  terms: "",
  items: [],
  active: true,
  sort: 0,
  usedBy: 0,
};

/** Reusable quote layouts. Leave amounts blank where they change per lead; counsellors fill them in. */
export default function QuoteTemplatesPage() {
  const { user } = useAdmin();
  const editable = can(user, "settings.manage");
  const [items, setItems] = useState<QuoteTemplate[] | null>(null);
  const [services, setServices] = useState<Service[]>([]);
  const [rates, setRates] = useState<ExchangeRate[]>([]);
  const [editing, setEditing] = useState<QuoteTemplate | null>(null);
  const [deleting, setDeleting] = useState<QuoteTemplate | null>(null);
  const [error, setError] = useState("");

  const load = () =>
    adminApi<{ items: QuoteTemplate[] }>("/quote-templates")
      .then((r) => setItems(r.items))
      .catch((e) => setError(e.message));
  useEffect(() => {
    load();
    adminApi<{ items: Service[] }>("/services").then((r) => setServices(r.items.filter((s) => s.active)), () => {});
    adminApi<{ items: ExchangeRate[] }>("/exchange-rates").then((r) => setRates(r.items), () => {});
  }, []);

  async function toggle(t: QuoteTemplate) {
    try {
      await adminApi(`/quote-templates/${t.id}`, { method: "PUT", body: { ...t, active: !t.active } });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't save.");
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Quote templates</h1>
          <p>Ready-made quotes counsellors start from. Only switched-on templates can be picked.</p>
        </div>
        {editable && !editing && (
          <button className="btn btn-primary" onClick={() => setEditing({ ...blank, sort: ((items?.length ?? 0) + 1) * 10 })}>
            New template
          </button>
        )}
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {editing && <TemplateEditor initial={editing} services={services} rates={rates} onDone={() => (setEditing(null), load())} />}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Template</th>
              <th>Lines</th>
              <th>Status</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr>
                <td colSpan={4} className="empty">
                  Loading…
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={4} className="empty">
                  No templates yet.
                </td>
              </tr>
            ) : (
              items.map((t) => {
                const blanks = t.items.filter((i) => i.amount == null).length;
                return (
                  <tr key={t.id} className={t.active ? "" : "muted"}>
                    <td>
                      <strong>{t.name}</strong>
                      <span className="sub">{[t.serviceName, t.country, t.studyLevel].filter(Boolean).join(" · ")}</span>
                    </td>
                    <td>
                      {t.items.length} line{t.items.length === 1 ? "" : "s"}
                      <span className="sub">
                        {(Object.keys(quoteKindLabels) as (keyof typeof quoteKindLabels)[])
                          .map((k) => [k, t.items.filter((i) => i.kind === k).length] as const)
                          .filter(([, n]) => n > 0)
                          .map(([k, n]) => `${n} ${quoteKindLabels[k].replace(" (estimates)", "").toLowerCase()}`)
                          .join(", ")}
                        {blanks > 0 && ` · ${blanks} filled per quote`}
                      </span>
                    </td>
                    <td>
                      {t.active ? <span className="pill-ok">On</span> : <span className="tag">Off</span>}
                      {t.usedBy > 0 && <span className="sub">Used by {t.usedBy} quote{t.usedBy === 1 ? "" : "s"}</span>}
                    </td>
                    <td style={{ whiteSpace: "nowrap", textAlign: "right" }}>
                      {editable && (
                        <>
                          <button className="btn btn-sm btn-light" onClick={() => setEditing(t)}>
                            Edit
                          </button>{" "}
                          <button className="btn btn-sm btn-light" onClick={() => toggle(t)}>
                            {t.active ? "Switch off" : "Switch on"}
                          </button>{" "}
                          {t.usedBy === 0 && (
                            <button className="btn btn-sm btn-light" onClick={() => setDeleting(t)}>
                              Delete
                            </button>
                          )}
                        </>
                      )}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
      {!editable && <p className="hint">Only staff who manage settings can change templates.</p>}
      {deleting && (
        <ConfirmDialog
          title={`Delete “${deleting.name}”?`}
          message="The template is removed. Quotes already made from it aren't affected."
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            try {
              await adminApi(`/quote-templates/${deleting.id}`, { method: "DELETE" });
            } catch (e) {
              setError(e instanceof Error ? e.message : "Couldn't delete.");
            }
            setDeleting(null);
            load();
          }}
        />
      )}
    </>
  );
}

function TemplateEditor({ initial, services, rates, onDone }: { initial: QuoteTemplate; services: Service[]; rates: ExchangeRate[]; onDone: () => void }) {
  const [t, setT] = useState(initial);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const rateMap = useMemo(() => Object.fromEntries(rates.filter((r) => r.nprPerUnit).map((r) => [r.currency, r.nprPerUnit as number])), [rates]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError("");
    setFields({});
    try {
      await adminApi(t.id ? `/quote-templates/${t.id}` : "/quote-templates", { method: t.id ? "PUT" : "POST", body: t });
      onDone();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
      setSaving(false);
    }
  }

  return (
    <form className="panel qe" onSubmit={save} style={{ marginBottom: "1rem" }}>
      <h2>{t.id ? `Edit ${initial.name}` : "New template"}</h2>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="form-row">
        <div className="field">
          <label htmlFor="qt-name">Name (staff only)</label>
          <input id="qt-name" value={t.name} maxLength={80} onChange={(e) => setT({ ...t, name: e.target.value })} aria-invalid={fields.name ? true : undefined} autoFocus />
          {fields.name && <span className="field-error">{fields.name}</span>}
        </div>
        <div className="field">
          <label htmlFor="qt-svc">Service</label>
          <select id="qt-svc" value={t.serviceId ?? 0} onChange={(e) => setT({ ...t, serviceId: Number(e.target.value) || null })}>
            <option value={0}>Any</option>
            {services.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </div>
      </div>
      <div className="form-row">
        <div className="field">
          <label htmlFor="qt-country">Country</label>
          <input id="qt-country" value={t.country} maxLength={60} onChange={(e) => setT({ ...t, country: e.target.value })} />
        </div>
        <div className="field">
          <label htmlFor="qt-level">Study level</label>
          <input id="qt-level" value={t.studyLevel} maxLength={60} onChange={(e) => setT({ ...t, studyLevel: e.target.value })} />
        </div>
      </div>
      <div className="field">
        <label htmlFor="qt-intro">Message at the top</label>
        <textarea id="qt-intro" rows={2} maxLength={1000} value={t.intro} onChange={(e) => setT({ ...t, intro: e.target.value })} />
      </div>
      <ItemsEditor items={t.items} onChange={(items) => setT({ ...t, items })} currencies={quoteCurrencies(rates)} services={services} rates={rateMap} errors={fields} templateMode />
      {fields.items && <span className="field-error">{fields.items}</span>}
      <div className="field">
        <label htmlFor="qt-terms">Small print</label>
        <textarea id="qt-terms" rows={2} maxLength={2000} value={t.terms} onChange={(e) => setT({ ...t, terms: e.target.value })} />
      </div>
      <label className="check">
        <input type="checkbox" checked={t.active} onChange={(e) => setT({ ...t, active: e.target.checked })} /> Switched on (counsellors can pick it)
      </label>
      <div style={{ display: "flex", gap: "0.5rem", marginTop: "1rem" }}>
        <button className="btn btn-primary" disabled={saving}>
          {saving ? "Saving…" : "Save template"}
        </button>
        <button type="button" className="btn btn-light" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}
