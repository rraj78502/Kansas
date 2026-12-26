"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { useInterestLists } from "@/components/admin/interests/InterestsPanel";
import {
  AdminApiError,
  adminApi,
  amounts,
  can,
  formatDay,
  formatMoney,
  invoiceStatusLabels,
  partnerKindLabels,
  stageLabel,
  type Invoice,
  type Partner,
  type PartnerCommission,
} from "@/lib/admin";

type Resp = { partner: Partner; invoices?: Invoice[]; stages: string[] };
const blankRule: PartnerCommission = {
  id: 0,
  partnerId: 0,
  serviceId: null,
  serviceName: "",
  label: "",
  basis: "gross",
  kind: "percent",
  rate: 0,
  currency: "",
  triggerStage: "enrolled",
  notes: "",
  active: true,
};

export default function PartnerPage() {
  const { id } = useParams<{ id: string }>();
  const { user } = useAdmin();
  const manage = can(user, "partners.manage");
  const lists = useInterestLists();
  const [data, setData] = useState<Resp | null>(null);
  const [form, setForm] = useState<Partner | null>(null);
  const [rule, setRule] = useState<PartnerCommission | null>(null);
  const [error, setError] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saved, setSaved] = useState(false);

  const load = () =>
    adminApi<Resp>(`/partners/${id}`)
      .then((d) => {
        setData(d);
        setForm({ ...d.partner, contacts: d.partner.contacts ?? [] });
      })
      .catch((e) => setError(e.message));
  useEffect(() => void load(), [id]);

  if (!data || !form) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;
  const p = data.partner;
  const set = (patch: Partial<Partner>) => setForm({ ...form, ...patch });

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setFields({});
    setSaved(false);
    try {
      const { applications: _a, outstanding: _o, commissions: _c, ...body } = form!;
      void _a;
      void _o;
      void _c;
      await adminApi(`/partners/${id}`, { method: "PUT", body: { ...body, contacts: form!.contacts?.map(({ id: _i, ...c }) => (void _i, c)) } });
      setSaved(true);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }

  async function saveRule(e: React.FormEvent) {
    e.preventDefault();
    if (!rule) return;
    setFields({});
    try {
      const { id: rid, partnerId: _p, serviceName: _s, ...body } = rule;
      void _p;
      void _s;
      await adminApi(rid ? `/partners/${id}/commissions/${rid}` : `/partners/${id}/commissions`, { method: rid ? "PUT" : "POST", body });
      setRule(null);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }

  return (
    <>
      <Link href="/admin/partners" className="back-link">
        ← Partners
      </Link>
      <div className="admin-head">
        <div>
          <h1>{p.name}</h1>
          <p>
            {partnerKindLabels[p.kind]} · {[p.city, p.country].filter(Boolean).join(", ")} · {p.applications} applications
            {p.outstanding && p.outstanding.length > 0 && <> · owed {amounts(p.outstanding)}</>}
          </p>
        </div>
        {!p.active && <span className="tag">Not active</span>}
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      <form className="panel" onSubmit={save}>
        <h2>Details</h2>
        <fieldset disabled={!manage} className="pi-fieldset">
          <div className="form-row">
            <div className="field">
              <label htmlFor="p-name">Name</label>
              <input id="p-name" value={form.name} onChange={(e) => set({ name: e.target.value })} />
              {fields.name && <span className="field-error">{fields.name}</span>}
            </div>
            <div className="field">
              <label htmlFor="p-kind">Kind</label>
              <select id="p-kind" value={form.kind} onChange={(e) => set({ kind: e.target.value })}>
                {Object.entries(partnerKindLabels).map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </div>
            <div className="field">
              <label htmlFor="p-web">Website</label>
              <input id="p-web" value={form.website} onChange={(e) => set({ website: e.target.value })} placeholder="https://" />
              {fields.website && <span className="field-error">{fields.website}</span>}
            </div>
          </div>
          <div className="form-row">
            <div className="field">
              <label htmlFor="p-country">Country</label>
              <input id="p-country" value={form.country} onChange={(e) => set({ country: e.target.value })} />
            </div>
            <div className="field">
              <label htmlFor="p-city">City</label>
              <input id="p-city" value={form.city} onChange={(e) => set({ city: e.target.value })} />
            </div>
            <div className="field">
              <label htmlFor="p-as">Agreement from</label>
              <input id="p-as" type="date" value={form.agreementStart ?? ""} onChange={(e) => set({ agreementStart: e.target.value || null })} />
            </div>
            <div className="field">
              <label htmlFor="p-ae">Agreement until</label>
              <input id="p-ae" type="date" value={form.agreementEnd ?? ""} onChange={(e) => set({ agreementEnd: e.target.value || null })} />
              {fields.agreementEnd && <span className="field-error">{fields.agreementEnd}</span>}
            </div>
          </div>
          <div className="field">
            <label htmlFor="p-bill">Billing address (printed on commission invoices)</label>
            <textarea id="p-bill" rows={2} value={form.billingAddress} onChange={(e) => set({ billingAddress: e.target.value })} />
          </div>
          <h3 className="vp-h">Contacts</h3>
          {form.contacts?.map((c, i) => (
            <div key={i} className="pi-contact">
              <input aria-label="Name" placeholder="Name" value={c.name} onChange={(e) => set({ contacts: form.contacts!.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)) })} />
              <input aria-label="Role" placeholder="Role" value={c.role} onChange={(e) => set({ contacts: form.contacts!.map((x, j) => (j === i ? { ...x, role: e.target.value } : x)) })} />
              <input aria-label="Email" placeholder="Email" value={c.email} onChange={(e) => set({ contacts: form.contacts!.map((x, j) => (j === i ? { ...x, email: e.target.value } : x)) })} />
              <input aria-label="Phone" placeholder="Phone" value={c.phone} onChange={(e) => set({ contacts: form.contacts!.map((x, j) => (j === i ? { ...x, phone: e.target.value } : x)) })} />
              <label className="check-row">
                <input
                  type="checkbox"
                  checked={c.isBilling}
                  onChange={(e) => set({ contacts: form.contacts!.map((x, j) => (j === i ? { ...x, isBilling: e.target.checked } : x)) })}
                />{" "}
                Invoices
              </label>
              <button type="button" className="link-btn" onClick={() => set({ contacts: form.contacts!.filter((_, j) => j !== i) })}>
                Remove
              </button>
              {fields[`contacts.${i}`] && <span className="field-error">{fields[`contacts.${i}`]}</span>}
            </div>
          ))}
          {manage && (
            <button type="button" className="btn btn-sm btn-light" onClick={() => set({ contacts: [...(form.contacts ?? []), { name: "", role: "", email: "", phone: "", isBilling: false }] })}>
              Add contact
            </button>
          )}
          <div className="field" style={{ marginTop: "1rem" }}>
            <label htmlFor="p-notes">Notes (staff only)</label>
            <textarea id="p-notes" rows={3} value={form.notes} onChange={(e) => set({ notes: e.target.value })} />
          </div>
          <label className="check-row">
            <input type="checkbox" checked={form.active} onChange={(e) => set({ active: e.target.checked })} /> Active partner
          </label>
        </fieldset>
        {manage && (
          <div className="vp-actions">
            <button className="btn btn-primary">Save partner</button>
            {saved && <span className="saved-note">Saved.</span>}
          </div>
        )}
      </form>

      {p.commissions && (
        <section className="panel">
          <div className="ad-head">
            <h2>Commission</h2>
            {manage && !rule && (
              <button className="btn btn-sm btn-light" onClick={() => setRule({ ...blankRule })}>
                Add commission
              </button>
            )}
          </div>
          <p className="muted">From the signed agreement. When an application with this partner reaches the stage, it appears on the Invoices page under “Ready to invoice”.</p>
          {p.commissions.length === 0 && <p className="muted">None yet.</p>}
          <ul className="vp-list">
            {p.commissions.map((c) => (
              <li key={c.id} className={c.active ? undefined : "vp-cancelled"}>
                <div>
                  <strong>{c.label}</strong> · {c.kind === "percent" ? `${c.rate}% of tuition` : formatMoney(c.currency, c.rate)} · {c.basis} · claim at{" "}
                  {stageLabel(c.triggerStage)}
                  {c.serviceName && <span className="muted"> · {c.serviceName} only</span>}
                  {c.notes && <small className="sub">{c.notes}</small>}
                </div>
                {manage && (
                  <span className="vp-actions">
                    <button className="btn btn-sm btn-light" onClick={() => setRule({ ...c })}>
                      Edit
                    </button>
                    <button
                      className="link-btn vp-del"
                      onClick={async () => {
                        if (!window.confirm("Remove this commission rate?")) return;
                        await adminApi(`/partners/${id}/commissions/${c.id}`, { method: "DELETE" });
                        await load();
                      }}
                    >
                      Remove
                    </button>
                  </span>
                )}
              </li>
            ))}
          </ul>
          {rule && (
            <form className="vp-form" onSubmit={saveRule}>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="r-label">Name</label>
                  <input id="r-label" value={rule.label} onChange={(e) => setRule({ ...rule, label: e.target.value })} placeholder="Postgraduate, first year" />
                  {fields.label && <span className="field-error">{fields.label}</span>}
                </div>
                <div className="field">
                  <label htmlFor="r-service">Service</label>
                  <select id="r-service" value={rule.serviceId ?? 0} onChange={(e) => setRule({ ...rule, serviceId: Number(e.target.value) || null })}>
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
                  <label htmlFor="r-kind">Type</label>
                  <select id="r-kind" value={rule.kind} onChange={(e) => setRule({ ...rule, kind: e.target.value as PartnerCommission["kind"] })}>
                    <option value="percent">% of tuition fee</option>
                    <option value="fixed">Fixed amount</option>
                  </select>
                </div>
                <div className="field">
                  <label htmlFor="r-rate">{rule.kind === "percent" ? "Percent" : "Amount"}</label>
                  <input id="r-rate" type="number" step="0.01" min={0} value={rule.rate || ""} onChange={(e) => setRule({ ...rule, rate: Number(e.target.value) })} />
                  {fields.rate && <span className="field-error">{fields.rate}</span>}
                </div>
                {rule.kind === "fixed" && (
                  <div className="field">
                    <label htmlFor="r-cur">Currency</label>
                    <input id="r-cur" value={rule.currency} maxLength={3} onChange={(e) => setRule({ ...rule, currency: e.target.value.toUpperCase() })} placeholder="GBP" />
                    {fields.currency && <span className="field-error">{fields.currency}</span>}
                  </div>
                )}
                <div className="field">
                  <label htmlFor="r-basis">Claim</label>
                  <select id="r-basis" value={rule.basis} onChange={(e) => setRule({ ...rule, basis: e.target.value as PartnerCommission["basis"] })}>
                    <option value="gross">Gross: partner pays Kansas</option>
                    <option value="net">Net: kept from fees collected</option>
                  </select>
                </div>
                <div className="field">
                  <label htmlFor="r-stage">Can be claimed at</label>
                  <select id="r-stage" value={rule.triggerStage} onChange={(e) => setRule({ ...rule, triggerStage: e.target.value })}>
                    {data.stages.map((s) => (
                      <option key={s} value={s}>
                        {stageLabel(s)}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
              <div className="field">
                <label htmlFor="r-notes">Notes (e.g. clause, instalments, bonuses)</label>
                <input id="r-notes" value={rule.notes} onChange={(e) => setRule({ ...rule, notes: e.target.value })} />
              </div>
              <label className="check-row">
                <input type="checkbox" checked={rule.active} onChange={(e) => setRule({ ...rule, active: e.target.checked })} /> In use
              </label>
              <div className="vp-actions">
                <button className="btn btn-primary btn-sm">Save commission</button>
                <button type="button" className="btn btn-light btn-sm" onClick={() => setRule(null)}>
                  Cancel
                </button>
              </div>
            </form>
          )}
        </section>
      )}

      {data.invoices && (
        <section className="panel">
          <h2>Invoices</h2>
          {data.invoices.length === 0 && <p className="muted">No invoices yet.</p>}
          <ul className="vp-list vp-plain">
            {data.invoices.map((i) => (
              <li key={i.id}>
                <Link href={`/admin/invoices/${i.id}`}>{i.number ?? "Draft"}</Link> · {i.issueDate ? formatDay(i.issueDate) : "not issued"} · {formatMoney(i.currency, i.total)} ·{" "}
                <span className={`iv-s iv-${i.overdue ? "overdue" : i.status}`}>{i.overdue ? "Overdue" : invoiceStatusLabels[i.status]}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  );
}
