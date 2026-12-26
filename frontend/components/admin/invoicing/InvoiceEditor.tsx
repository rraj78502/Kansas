"use client";

import { useEffect, useState } from "react";
import { AdminApiError, adminApi, formatMoney, type Invoice, type InvoiceItem, type Partner } from "@/lib/admin";

export type InvoiceDraft = {
  kind: "commission" | "client";
  partnerId: number | null;
  applicationId: number | null;
  enquiryId: number | null;
  commissionId: number | null;
  scheduleIds: number[];
  billTo: string;
  currency: string;
  dueDate: string | null;
  taxLabel: string;
  taxPercent: number;
  discount: number;
  notes: string;
  internalNote: string;
  items: InvoiceItem[];
};

export function draftFrom(i: Invoice): InvoiceDraft {
  return {
    kind: i.kind,
    partnerId: i.partnerId,
    applicationId: i.applicationId,
    enquiryId: null,
    commissionId: i.commissionId,
    scheduleIds: i.scheduleIds ?? [],
    billTo: i.billTo,
    currency: i.currency,
    dueDate: i.dueDate,
    taxLabel: i.taxLabel,
    taxPercent: i.taxPercent,
    discount: i.discount,
    notes: i.notes,
    internalNote: i.internalNote,
    items: (i.items ?? []).map(({ description, quantity, unitAmount }) => ({ description, quantity, unitAmount })),
  };
}

const r2 = (n: number) => Math.round(n * 100) / 100;

/** Totals the same way the server does, for the live preview. */
export function totals(d: InvoiceDraft) {
  const subtotal = r2(d.items.reduce((s, it) => s + r2((it.quantity || 0) * (it.unitAmount || 0)), 0));
  const discount = r2(Math.min(Math.max(d.discount || 0, 0), Math.max(subtotal, 0)));
  const tax = r2(((subtotal - discount) * (d.taxPercent || 0)) / 100);
  return { subtotal, discount, tax, total: r2(subtotal - discount + tax) };
}

/** Form for a draft invoice; create (no id) or update. */
export default function InvoiceEditor({ id, initial, onSaved, onCancel }: { id?: number; initial: InvoiceDraft; onSaved: (id: number) => void; onCancel?: () => void }) {
  const [d, setD] = useState<InvoiceDraft>(initial);
  const [partners, setPartners] = useState<Partner[]>([]);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (patch: Partial<InvoiceDraft>) => setD({ ...d, ...patch });
  const t = totals(d);

  useEffect(() => {
    adminApi<{ items: Partner[] }>("/partners")
      .then((r) => setPartners(r.items))
      .catch(() => {});
  }, []);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setFields({});
    setError("");
    try {
      const body = { ...d, items: d.items.filter((it) => it.description.trim() || it.unitAmount) };
      if (id) {
        await adminApi(`/invoices/${id}`, { method: "PUT", body });
        onSaved(id);
      } else {
        const r = await adminApi<Invoice>("/invoices", { method: "POST", body });
        onSaved(r.id);
      }
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setBusy(false);
    }
  }

  const item = (k: number, patch: Partial<InvoiceItem>) => set({ items: d.items.map((it, j) => (j === k ? { ...it, ...patch } : it)) });

  return (
    <form className="panel" onSubmit={save}>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="form-row">
        {!id && (
          <div className="field">
            <label htmlFor="iv-kind">Invoice to</label>
            <select id="iv-kind" value={d.kind} onChange={(e) => set({ kind: e.target.value as InvoiceDraft["kind"] })}>
              <option value="client">A student</option>
              <option value="commission">A partner (commission)</option>
            </select>
          </div>
        )}
        {d.kind === "commission" && (
          <div className="field">
            <label htmlFor="iv-partner">Partner</label>
            <select
              id="iv-partner"
              value={d.partnerId ?? 0}
              onChange={(e) => {
                const p = partners.find((x) => x.id === Number(e.target.value));
                set({ partnerId: p?.id ?? null, billTo:
                    p && !d.billTo
                      ? p.billingAddress.toLowerCase().startsWith(p.name.toLowerCase())
                        ? p.billingAddress
                        : `${p.name}\n${p.billingAddress}`.trim()
                      : d.billTo });
              }}
            >
              <option value={0}>Choose…</option>
              {partners.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
            {fields.partnerId && <span className="field-error">{fields.partnerId}</span>}
          </div>
        )}
        <div className="field">
          <label htmlFor="iv-cur">Currency</label>
          <input id="iv-cur" value={d.currency} maxLength={3} onChange={(e) => set({ currency: e.target.value.toUpperCase() })} />
          {fields.currency && <span className="field-error">{fields.currency}</span>}
        </div>
        <div className="field">
          <label htmlFor="iv-due">Due</label>
          <input id="iv-due" type="date" value={d.dueDate ?? ""} onChange={(e) => set({ dueDate: e.target.value || null })} />
          {fields.dueDate && <span className="field-error">{fields.dueDate}</span>}
        </div>
      </div>
      {(fields.applicationId || fields.enquiryId || fields.kind) && <span className="field-error">{fields.applicationId || fields.enquiryId || fields.kind}</span>}
      <div className="field">
        <label htmlFor="iv-bill">Bill to</label>
        <textarea id="iv-bill" rows={3} value={d.billTo} onChange={(e) => set({ billTo: e.target.value })} />
      </div>

      <table className="iv-items">
        <thead>
          <tr>
            <th>Description</th>
            <th className="num">Qty</th>
            <th className="num">Price</th>
            <th className="num">Amount</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {d.items.map((it, k) => (
            <tr key={k}>
              <td>
                <input aria-label={`Line ${k + 1} description`} value={it.description} onChange={(e) => item(k, { description: e.target.value })} />
                {fields[`items.${k}`] && <span className="field-error">{fields[`items.${k}`]}</span>}
              </td>
              <td className="num">
                <input aria-label={`Line ${k + 1} quantity`} type="number" min={0} step="any" value={it.quantity} onChange={(e) => item(k, { quantity: Number(e.target.value) })} />
              </td>
              <td className="num">
                <input aria-label={`Line ${k + 1} price`} type="number" min={0} step="0.01" value={it.unitAmount || ""} onChange={(e) => item(k, { unitAmount: Number(e.target.value) })} />
              </td>
              <td className="num">{formatMoney(d.currency || "NPR", r2(it.quantity * it.unitAmount))}</td>
              <td>
                {d.items.length > 1 && (
                  <button type="button" className="link-btn" onClick={() => set({ items: d.items.filter((_, j) => j !== k) })} aria-label={`Remove line ${k + 1}`}>
                    ✕
                  </button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {fields.items && <span className="field-error">{fields.items}</span>}
      <button type="button" className="btn btn-sm btn-light" onClick={() => set({ items: [...d.items, { description: "", quantity: 1, unitAmount: 0 }] })}>
        Add line
      </button>

      <div className="form-row" style={{ marginTop: "1rem" }}>
        <div className="field">
          <label htmlFor="iv-disc">Discount</label>
          <input id="iv-disc" type="number" min={0} step="0.01" value={d.discount || ""} onChange={(e) => set({ discount: Number(e.target.value) })} />
          {fields.discount && <span className="field-error">{fields.discount}</span>}
        </div>
        <div className="field">
          <label htmlFor="iv-taxl">Tax name</label>
          <input id="iv-taxl" value={d.taxLabel} onChange={(e) => set({ taxLabel: e.target.value })} placeholder="e.g. VAT (leave empty if none)" />
          {fields.taxLabel && <span className="field-error">{fields.taxLabel}</span>}
        </div>
        <div className="field">
          <label htmlFor="iv-taxp">Tax %</label>
          <input id="iv-taxp" type="number" min={0} max={50} step="0.01" value={d.taxPercent || ""} onChange={(e) => set({ taxPercent: Number(e.target.value) })} />
          {fields.taxPercent && <span className="field-error">{fields.taxPercent}</span>}
        </div>
      </div>
      <dl className="iv-totals">
        <dt>Subtotal</dt>
        <dd>{formatMoney(d.currency || "NPR", t.subtotal)}</dd>
        {t.discount > 0 && (
          <>
            <dt>Discount</dt>
            <dd>−{formatMoney(d.currency || "NPR", t.discount)}</dd>
          </>
        )}
        {t.tax > 0 && (
          <>
            <dt>
              {d.taxLabel || "Tax"} ({d.taxPercent}%)
            </dt>
            <dd>{formatMoney(d.currency || "NPR", t.tax)}</dd>
          </>
        )}
        <dt className="iv-total">Total</dt>
        <dd className="iv-total">{formatMoney(d.currency || "NPR", t.total)}</dd>
      </dl>

      <div className="field">
        <label htmlFor="iv-notes">Note on the invoice</label>
        <textarea id="iv-notes" rows={2} value={d.notes} onChange={(e) => set({ notes: e.target.value })} />
      </div>
      <div className="field">
        <label htmlFor="iv-int">Internal note (not printed)</label>
        <textarea id="iv-int" rows={2} value={d.internalNote} onChange={(e) => set({ internalNote: e.target.value })} />
      </div>
      <div className="vp-actions">
        <button className="btn btn-primary" disabled={busy}>
          {id ? "Save draft" : "Create draft"}
        </button>
        {onCancel && (
          <button type="button" className="btn btn-light" onClick={onCancel}>
            Cancel
          </button>
        )}
      </div>
    </form>
  );
}
