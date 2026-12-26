"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { HistoryList } from "@/components/admin/interests/InterestsPanel";
import InvoiceEditor, { draftFrom } from "@/components/admin/invoicing/InvoiceEditor";
import { AdminApiError, adminApi, formatDay, formatMoney, invoiceStatusLabels, type HistoryEvent, type Invoice, type InvoicingSettings } from "@/lib/admin";

type Company = { name: string; legalName: string; email: string; phone: string; address: string };
type Resp = { invoice: Invoice; events: HistoryEvent[]; invoicing: InvoicingSettings; company: Company; canEmail: boolean };
const methods: Record<string, string> = { "": "—", bank: "Bank transfer", cash: "Cash", card: "Card", wallet: "Wallet (eSewa, Khalti…)", other: "Other" };

export default function InvoicePage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [data, setData] = useState<Resp | null>(null);
  const [error, setError] = useState("");
  const [msg, setMsg] = useState("");
  const [editing, setEditing] = useState(false);
  const [panel, setPanel] = useState<"" | "issue" | "pay" | "void" | "email">("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
  const [issue, setIssue] = useState({ issueDate: today, dueDate: "" });
  const [pay, setPay] = useState({ amount: 0, paidOn: today, method: "bank", reference: "" });
  const [reason, setReason] = useState("");
  const [to, setTo] = useState("");

  const load = () =>
    adminApi<Resp>(`/invoices/${id}`)
      .then((d) => {
        setData(d);
        setIssue({ issueDate: today, dueDate: d.invoice.dueDate ?? "" });
        setPay((p) => ({ ...p, amount: Math.round((d.invoice.total - d.invoice.paid) * 100) / 100 }));
      })
      .catch((e) => setError(e.message));
  useEffect(() => void load(), [id]);

  async function act(path: string, body: unknown, done: string) {
    setFields({});
    setError("");
    setMsg("");
    try {
      const d = await adminApi<Resp>(`/invoices/${id}${path}`, { method: "POST", body });
      setData(d);
      setPanel("");
      setMsg(done);
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Something went wrong.");
    }
  }

  if (!data) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;
  const inv = data.invoice;
  const owed = Math.round((inv.total - inv.paid) * 100) / 100;
  const status = inv.overdue ? "overdue" : inv.status;

  if (editing)
    return (
      <>
        <button className="back-link link-btn" onClick={() => setEditing(false)}>
          ← Back to the draft
        </button>
        <h1>Edit draft</h1>
        <InvoiceEditor
          id={inv.id}
          initial={draftFrom(inv)}
          onSaved={() => {
            setEditing(false);
            setMsg("Draft saved.");
            void load();
          }}
          onCancel={() => setEditing(false)}
        />
      </>
    );

  return (
    <>
      <div className="no-print">
        <Link href="/admin/invoices" className="back-link">
          ← Invoices
        </Link>
        <div className="admin-head">
          <div>
            <h1>
              {inv.number ?? "Draft invoice"} <span className={`iv-s iv-${status}`}>{inv.overdue ? "Overdue" : invoiceStatusLabels[inv.status]}</span>
            </h1>
            <p>
              {inv.kind === "commission" ? (
                <>
                  Commission claim to{" "}
                  {inv.partnerId ? <Link href={`/admin/partners/${inv.partnerId}`}>{inv.partnerName}</Link> : inv.partnerName}
                </>
              ) : (
                <>Student invoice{inv.personName && <> · {inv.enquiryId ? <Link href={`/admin/enquiries/${inv.enquiryId}`}>{inv.personName}</Link> : inv.personName}</>}</>
              )}
              {inv.applicationId && (
                <>
                  {" "}
                  · <Link href={`/admin/applications/${inv.applicationId}#money`}>application</Link>
                </>
              )}
              {inv.emailedAt && <> · emailed {formatDay(inv.emailedAt.slice(0, 10))}</>}
            </p>
          </div>
          <div className="vp-actions">
            {inv.status === "draft" && (
              <>
                <button className="btn btn-light" onClick={() => setEditing(true)}>
                  Edit
                </button>
                <button className="btn btn-primary" onClick={() => setPanel("issue")}>
                  Issue
                </button>
              </>
            )}
            {(inv.status === "issued" || inv.status === "part_paid") && (
              <button className="btn btn-primary" onClick={() => setPanel("pay")}>
                Record payment
              </button>
            )}
            {inv.number && inv.status !== "void" && (
              <>
                <button className="btn btn-light" onClick={() => window.print()}>
                  Print / PDF
                </button>
                {data.canEmail && (
                  <button className="btn btn-light" onClick={() => setPanel("email")}>
                    Email
                  </button>
                )}
              </>
            )}
            {inv.status === "issued" && inv.paid === 0 && (
              <button className="btn btn-light" onClick={() => setPanel("void")}>
                Void
              </button>
            )}
            {inv.status === "draft" && (
              <button
                className="link-btn vp-del"
                onClick={async () => {
                  if (!window.confirm("Delete this draft?")) return;
                  try {
                    await adminApi(`/invoices/${id}`, { method: "DELETE" });
                    router.push("/admin/invoices");
                  } catch (e) {
                    setError(e instanceof Error ? e.message : "Couldn't delete.");
                  }
                }}
              >
                Delete draft
              </button>
            )}
          </div>
        </div>
        {error && <div className="alert alert-error">{error}</div>}
        {msg && <div className="alert alert-ok">{msg}</div>}
        {inv.internalNote && <div className="alert alert-warn">{inv.internalNote}</div>}
        {inv.status === "void" && <div className="alert alert-warn">Voided: {inv.voidReason}. The number stays used so the sequence has no gaps.</div>}

        {panel === "issue" && (
          <form className="panel vp-form" onSubmit={(e) => (e.preventDefault(), act("/issue", issue, "Issued. It can no longer be edited."))}>
            <p>Issuing gives the invoice its number. After that it can't be edited, only voided.</p>
            <div className="form-row">
              <div className="field">
                <label htmlFor="is-date">Issue date</label>
                <input id="is-date" type="date" value={issue.issueDate} onChange={(e) => setIssue({ ...issue, issueDate: e.target.value })} />
                {fields.issueDate && <span className="field-error">{fields.issueDate}</span>}
              </div>
              <div className="field">
                <label htmlFor="is-due">Due date</label>
                <input id="is-due" type="date" value={issue.dueDate} onChange={(e) => setIssue({ ...issue, dueDate: e.target.value })} />
                {fields.dueDate && <span className="field-error">{fields.dueDate}</span>}
              </div>
            </div>
            {fields.items && <span className="field-error">{fields.items}</span>}
            <div className="vp-actions">
              <button className="btn btn-primary">Issue invoice</button>
              <button type="button" className="btn btn-light" onClick={() => setPanel("")}>
                Cancel
              </button>
            </div>
          </form>
        )}
        {panel === "pay" && (
          <form className="panel vp-form" onSubmit={(e) => (e.preventDefault(), act("/payments", pay, "Payment recorded."))}>
            <div className="form-row">
              <div className="field">
                <label htmlFor="pay-amt">Amount ({inv.currency})</label>
                <input id="pay-amt" type="number" min={0} step="0.01" value={pay.amount || ""} onChange={(e) => setPay({ ...pay, amount: Number(e.target.value) })} />
                {fields.amount && <span className="field-error">{fields.amount}</span>}
              </div>
              <div className="field">
                <label htmlFor="pay-on">Received on</label>
                <input id="pay-on" type="date" max={today} value={pay.paidOn} onChange={(e) => setPay({ ...pay, paidOn: e.target.value })} />
                {fields.paidOn && <span className="field-error">{fields.paidOn}</span>}
              </div>
              <div className="field">
                <label htmlFor="pay-m">How</label>
                <select id="pay-m" value={pay.method} onChange={(e) => setPay({ ...pay, method: e.target.value })}>
                  {Object.entries(methods).map(([k, l]) => (
                    <option key={k} value={k}>
                      {k ? l : "Not recorded"}
                    </option>
                  ))}
                </select>
              </div>
              <div className="field">
                <label htmlFor="pay-ref">Reference</label>
                <input id="pay-ref" value={pay.reference} onChange={(e) => setPay({ ...pay, reference: e.target.value })} placeholder="Bank or receipt reference" />
              </div>
            </div>
            <div className="vp-actions">
              <button className="btn btn-primary">Record payment</button>
              <button type="button" className="btn btn-light" onClick={() => setPanel("")}>
                Cancel
              </button>
            </div>
          </form>
        )}
        {panel === "void" && (
          <form className="panel vp-form" onSubmit={(e) => (e.preventDefault(), act("/void", { reason }, "Invoice voided."))}>
            <div className="field">
              <label htmlFor="void-r">Why is it cancelled?</label>
              <input id="void-r" value={reason} onChange={(e) => setReason(e.target.value)} />
              {fields.reason && <span className="field-error">{fields.reason}</span>}
            </div>
            <div className="vp-actions">
              <button className="btn btn-primary">Void invoice</button>
              <button type="button" className="btn btn-light" onClick={() => setPanel("")}>
                Cancel
              </button>
            </div>
          </form>
        )}
        {panel === "email" && (
          <form className="panel vp-form" onSubmit={(e) => (e.preventDefault(), act("/email", { to }, "Invoice emailed."))}>
            <div className="field">
              <label htmlFor="em-to">Send to</label>
              <input id="em-to" type="email" value={to} onChange={(e) => setTo(e.target.value)} placeholder={inv.kind === "commission" ? "Billing contact of the partner" : "The student's email"} />
              {fields.to && <span className="field-error">{fields.to}</span>}
              <small className="muted">Leave empty to use the partner&apos;s billing contact or the student&apos;s email on file.</small>
            </div>
            <div className="vp-actions">
              <button className="btn btn-primary">Send</button>
              <button type="button" className="btn btn-light" onClick={() => setPanel("")}>
                Cancel
              </button>
            </div>
          </form>
        )}
      </div>

      <article className={`iv-doc${inv.status === "void" ? " iv-void" : ""}`}>
        <header className="iv-doc-head">
          <div>
            <strong className="iv-co">{data.company.legalName || data.company.name}</strong>
            <div className="iv-pre">{data.company.address}</div>
            <div>{[data.company.phone, data.company.email].filter(Boolean).join(" · ")}</div>
            {data.invoicing.taxNumber && <div>PAN/VAT: {data.invoicing.taxNumber}</div>}
          </div>
          <div className="iv-doc-meta">
            <h2>{inv.status === "draft" ? "DRAFT" : "INVOICE"}</h2>
            <dl>
              <dt>Number</dt>
              <dd>{inv.number ?? "—"}</dd>
              <dt>Issued</dt>
              <dd>{inv.issueDate ? formatDay(inv.issueDate) : "—"}</dd>
              <dt>Due</dt>
              <dd>{inv.dueDate ? formatDay(inv.dueDate) : "—"}</dd>
            </dl>
          </div>
        </header>
        <div className="iv-billto">
          <small>Bill to</small>
          <div className="iv-pre">{inv.billTo || inv.partnerName || inv.personName}</div>
        </div>
        <table className="iv-lines">
          <thead>
            <tr>
              <th>Description</th>
              <th className="num">Qty</th>
              <th className="num">Price</th>
              <th className="num">Amount</th>
            </tr>
          </thead>
          <tbody>
            {inv.items?.map((it, k) => (
              <tr key={k}>
                <td>{it.description}</td>
                <td className="num">{it.quantity}</td>
                <td className="num">{formatMoney(inv.currency, it.unitAmount)}</td>
                <td className="num">{formatMoney(inv.currency, it.amount ?? 0)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <dl className="iv-totals">
          <dt>Subtotal</dt>
          <dd>{formatMoney(inv.currency, inv.subtotal)}</dd>
          {inv.discount > 0 && (
            <>
              <dt>Discount</dt>
              <dd>−{formatMoney(inv.currency, inv.discount)}</dd>
            </>
          )}
          {inv.tax > 0 && (
            <>
              <dt>
                {inv.taxLabel} ({inv.taxPercent}%)
              </dt>
              <dd>{formatMoney(inv.currency, inv.tax)}</dd>
            </>
          )}
          <dt className="iv-total">Total</dt>
          <dd className="iv-total">{formatMoney(inv.currency, inv.total)}</dd>
          {inv.paid > 0 && (
            <>
              <dt>Paid</dt>
              <dd>−{formatMoney(inv.currency, inv.paid)}</dd>
              <dt className="iv-total">Still to pay</dt>
              <dd className="iv-total">{formatMoney(inv.currency, owed)}</dd>
            </>
          )}
        </dl>
        {inv.notes && <p className="iv-pre">{inv.notes}</p>}
        {data.invoicing.bankDetails && (
          <div className="iv-bank">
            <small>Payment details</small>
            <div className="iv-pre">{data.invoicing.bankDetails}</div>
          </div>
        )}
        {data.invoicing.footer && <footer className="iv-foot">{data.invoicing.footer}</footer>}
      </article>

      <div className="no-print">
        {inv.payments && inv.payments.length > 0 && (
          <section className="panel">
            <h2>Payments</h2>
            <ul className="vp-list">
              {inv.payments.map((p) => (
                <li key={p.id}>
                  <div>
                    <strong>{formatMoney(inv.currency, p.amount)}</strong> on {formatDay(p.paidOn)} · {methods[p.method] ?? p.method}
                    {p.reference && <> · {p.reference}</>}
                    <small className="sub">Recorded by {p.by || "someone"}</small>
                  </div>
                  <button
                    className="link-btn vp-del"
                    onClick={async () => {
                      if (!window.confirm("Remove this payment? Use this only to correct a mistake.")) return;
                      try {
                        setData(await adminApi<Resp>(`/invoices/${id}/payments/${p.id}`, { method: "DELETE" }));
                      } catch (e) {
                        setError(e instanceof Error ? e.message : "Couldn't remove.");
                      }
                    }}
                  >
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          </section>
        )}
        <section className="panel">
          <h2>History</h2>
          <HistoryList items={data.events} />
        </section>
      </div>
    </>
  );
}
