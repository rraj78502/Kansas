"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import {
  AdminApiError,
  adminApi,
  applicationStages,
  can,
  formatDay,
  formatMoney,
  invoiceStatusLabels,
  stageLabel,
  type Invoice,
  type InvoiceSchedule,
  type Partner,
  type PartnerCommission,
} from "@/lib/admin";

type Money = {
  applicationId: number;
  stage: string;
  partnerId: number | null;
  partnerName: string;
  tuitionFee: number | null;
  tuitionCurrency: string;
  commissions: PartnerCommission[] | null;
  schedules: InvoiceSchedule[];
  invoices: Invoice[] | null;
};
type Resp = { money: Money; canInvoice: boolean; seeCommission: boolean };

/** Partner, tuition fee, expected commission, planned student payments and invoices of one application. */
export default function MoneyPanel({ applicationId, stage }: { applicationId: number; stage: string }) {
  const { user } = useAdmin();
  const [data, setData] = useState<Resp | null>(null);
  const [partners, setPartners] = useState<Partner[] | null>(null);
  const [form, setForm] = useState({ partnerId: 0, fee: "", currency: "" });
  const [sched, setSched] = useState<{ description: string; amount: string; currency: string; dueStage: string; dueOn: string } | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  const apply = (d: Resp) => {
    setData(d);
    setForm({ partnerId: d.money.partnerId ?? 0, fee: d.money.tuitionFee != null ? String(d.money.tuitionFee) : "", currency: d.money.tuitionCurrency });
  };
  const load = () =>
    adminApi<Resp>(`/applications/${applicationId}/money`)
      .then(apply)
      .catch((e) => setError(e.message));
  useEffect(() => void load(), [applicationId, stage]);
  useEffect(() => {
    if (can(user, "partners.view|partners.manage|invoices.manage"))
      adminApi<{ items: Partner[] }>("/partners")
        .then((r) => setPartners(r.items))
        .catch(() => setPartners([]));
  }, [user]);

  if (!data) return error ? <div className="alert alert-error">{error}</div> : null;
  const m = data.money;
  const reached = (s: string) => {
    const path: string[] = applicationStages.map((x) => x.value);
    return path.indexOf(m.stage) >= path.indexOf(s) && path.indexOf(s) >= 0;
  };

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setFields({});
    setSaved(false);
    try {
      const fee = form.fee.trim() === "" ? null : Number(form.fee);
      apply(
        await adminApi<Resp>(`/applications/${applicationId}/money`, {
          method: "PUT",
          body: { partnerId: form.partnerId, tuitionFee: fee, clearFee: fee === null, tuitionCurrency: form.currency },
        }),
      );
      setSaved(true);
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }

  async function addSchedule(e: React.FormEvent) {
    e.preventDefault();
    if (!sched) return;
    setFields({});
    try {
      await adminApi(`/applications/${applicationId}/schedules`, {
        method: "POST",
        body: { description: sched.description, amount: Number(sched.amount), currency: sched.currency, dueStage: sched.dueStage, dueOn: sched.dueOn || null },
      });
      setSched(null);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }

  return (
    <section className="panel" id="money">
      <h2>Partner and money</h2>
      {error && <div className="alert alert-error">{error}</div>}
      {partners !== null && (
        <form className="form-row mp-row" onSubmit={save}>
          <div className="field">
            <label htmlFor="mp-partner">Partner</label>
            <select id="mp-partner" value={form.partnerId} onChange={(e) => setForm({ ...form, partnerId: Number(e.target.value) })}>
              <option value={0}>No partner</option>
              {partners.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
              {m.partnerId && !partners.some((p) => p.id === m.partnerId) && <option value={m.partnerId}>{m.partnerName}</option>}
            </select>
            {fields.partnerId && <span className="field-error">{fields.partnerId}</span>}
          </div>
          <div className="field">
            <label htmlFor="mp-fee">Tuition fee, first year</label>
            <input id="mp-fee" type="number" min={0} step="0.01" value={form.fee} onChange={(e) => setForm({ ...form, fee: e.target.value })} />
            {fields.tuitionFee && <span className="field-error">{fields.tuitionFee}</span>}
          </div>
          <div className="field mp-cur">
            <label htmlFor="mp-cur">Currency</label>
            <input id="mp-cur" maxLength={3} value={form.currency} onChange={(e) => setForm({ ...form, currency: e.target.value.toUpperCase() })} placeholder="GBP" />
            {fields.tuitionCurrency && <span className="field-error">{fields.tuitionCurrency}</span>}
          </div>
          <div className="field">
            <button className="btn btn-light">Save</button>
            {saved && <span className="saved-note">Saved.</span>}
          </div>
        </form>
      )}

      {data.seeCommission && m.partnerId && (
        <>
          <h3 className="vp-h">Expected commission</h3>
          {m.commissions && m.commissions.length > 0 ? (
            <ul className="vp-list vp-plain">
              {m.commissions.map((c) => {
                const amount = c.kind === "fixed" ? formatMoney(c.currency, c.rate) : m.tuitionFee != null ? formatMoney(m.tuitionCurrency || "GBP", Math.round(m.tuitionFee * c.rate) / 100) : null;
                const invoiced = m.invoices?.find((i) => i.commissionId === c.id && i.status !== "void");
                return (
                  <li key={c.id}>
                    <strong>{c.label}</strong>: {amount ?? <span className="pill-warn">enter the tuition fee</span>}
                    {c.kind === "percent" && <span className="muted"> ({c.rate}%)</span>} ·{" "}
                    {invoiced ? (
                      <Link href={`/admin/invoices/${invoiced.id}`}>invoiced {invoiced.number ?? "(draft)"}</Link>
                    ) : reached(c.triggerStage) ? (
                      <Link href="/admin/invoices">ready to invoice</Link>
                    ) : (
                      <span className="muted">claim at {stageLabel(c.triggerStage)}</span>
                    )}
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className="muted">
              No commission rate for this service. <Link href={`/admin/partners/${m.partnerId}`}>Add one on the partner</Link>.
            </p>
          )}
        </>
      )}

      {data.canInvoice && (
        <>
          <div className="ad-head">
            <h3 className="vp-h">Planned student payments</h3>
            {!sched && (
              <button className="btn btn-sm btn-light" onClick={() => setSched({ description: "", amount: "", currency: "NPR", dueStage: "offer", dueOn: "" })}>
                Plan a payment
              </button>
            )}
          </div>
          {m.schedules.length === 0 && !sched && <p className="muted">None. Plan instalments of the service fee here; they appear under Invoices when due.</p>}
          <ul className="vp-list">
            {m.schedules.map((s) => (
              <li key={s.id}>
                <div>
                  <strong>{s.description}</strong> · {formatMoney(s.currency, s.amount)} · due {s.dueStage ? `at ${stageLabel(s.dueStage)}` : `on ${formatDay(s.dueOn)}`}
                </div>
                {s.invoiceId ? (
                  <Link href={`/admin/invoices/${s.invoiceId}`}>{s.invoiceNumber === "draft" ? "Draft invoice" : s.invoiceNumber}</Link>
                ) : (
                  <button
                    className="link-btn vp-del"
                    onClick={async () => {
                      try {
                        await adminApi(`/applications/${applicationId}/schedules/${s.id}`, { method: "DELETE" });
                        await load();
                      } catch (e) {
                        setError(e instanceof Error ? e.message : "Couldn't remove.");
                      }
                    }}
                  >
                    Remove
                  </button>
                )}
              </li>
            ))}
          </ul>
          {sched && (
            <form className="vp-form" onSubmit={addSchedule}>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="sc-desc">For</label>
                  <input id="sc-desc" value={sched.description} onChange={(e) => setSched({ ...sched, description: e.target.value })} placeholder="Service fee, second half" />
                  {fields.description && <span className="field-error">{fields.description}</span>}
                </div>
                <div className="field">
                  <label htmlFor="sc-amt">Amount</label>
                  <input id="sc-amt" type="number" min={0} step="0.01" value={sched.amount} onChange={(e) => setSched({ ...sched, amount: e.target.value })} />
                  {fields.amount && <span className="field-error">{fields.amount}</span>}
                </div>
                <div className="field mp-cur">
                  <label htmlFor="sc-cur">Currency</label>
                  <input id="sc-cur" maxLength={3} value={sched.currency} onChange={(e) => setSched({ ...sched, currency: e.target.value.toUpperCase() })} />
                  {fields.currency && <span className="field-error">{fields.currency}</span>}
                </div>
                <div className="field">
                  <label htmlFor="sc-stage">Due at stage</label>
                  <select id="sc-stage" value={sched.dueStage} onChange={(e) => setSched({ ...sched, dueStage: e.target.value })}>
                    <option value="">— or on a date —</option>
                    {applicationStages
                      .filter((s) => !["visa_refused", "withdrawn"].includes(s.value))
                      .map((s) => (
                        <option key={s.value} value={s.value}>
                          {s.label}
                        </option>
                      ))}
                  </select>
                  {fields.dueStage && <span className="field-error">{fields.dueStage}</span>}
                </div>
                {!sched.dueStage && (
                  <div className="field">
                    <label htmlFor="sc-on">Due on</label>
                    <input id="sc-on" type="date" value={sched.dueOn} onChange={(e) => setSched({ ...sched, dueOn: e.target.value })} />
                    {fields.dueOn && <span className="field-error">{fields.dueOn}</span>}
                  </div>
                )}
              </div>
              <div className="vp-actions">
                <button className="btn btn-primary btn-sm">Add</button>
                <button type="button" className="btn btn-light btn-sm" onClick={() => setSched(null)}>
                  Cancel
                </button>
              </div>
            </form>
          )}

          <div className="ad-head">
            <h3 className="vp-h">Invoices</h3>
            <Link className="btn btn-sm btn-light" href={`/admin/invoices/new?application=${applicationId}`}>
              New student invoice
            </Link>
          </div>
          {m.invoices && m.invoices.length > 0 ? (
            <ul className="vp-list vp-plain">
              {m.invoices.map((i) => (
                <li key={i.id}>
                  <Link href={`/admin/invoices/${i.id}`}>{i.number ?? "Draft"}</Link> · {i.kind === "commission" ? `commission to ${i.partnerName}` : "student"} ·{" "}
                  {formatMoney(i.currency, i.total)} · <span className={`iv-s iv-${i.overdue ? "overdue" : i.status}`}>{i.overdue ? "Overdue" : invoiceStatusLabels[i.status]}</span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="muted">No invoices yet.</p>
          )}
        </>
      )}
    </section>
  );
}
