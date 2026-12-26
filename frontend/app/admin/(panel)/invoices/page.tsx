"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import Pager from "@/components/admin/Pager";
import {
  AdminApiError,
  adminApi,
  amounts,
  can,
  formatDay,
  formatMoney,
  invoiceStatusLabels,
  stageLabel,
  type CurrencyAmount,
  type DueItem,
  type Invoice,
  type InvoicingSettings,
  type Paged,
} from "@/lib/admin";

type Stats = { outstanding: CurrencyAmount[]; overdue: CurrencyAmount[]; received30: CurrencyAmount[]; drafts: number; overdueCount: number };

export default function InvoicesPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Invoices />
    </Suspense>
  );
}

function Invoices() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const { user } = useAdmin();
  const status = params.get("status") ?? "";
  const kind = params.get("kind") ?? "";
  const q = params.get("q") ?? "";
  const page = Number(params.get("page") ?? 1);
  const [stats, setStats] = useState<{ stats: Stats; due: DueItem[] } | null>(null);
  const [list, setList] = useState<Paged<Invoice> | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");

  const update = (patch: Record<string, string>) => {
    const p = new URLSearchParams(params.toString());
    for (const [k, v] of Object.entries({ page: "1", ...patch })) {
      if (v) p.set(k, v);
      else p.delete(k);
    }
    router.replace(`${pathname}?${p}`);
  };

  useEffect(() => {
    adminApi<{ stats: Stats; due: DueItem[] }>("/invoices/stats")
      .then(setStats)
      .catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    adminApi<Paged<Invoice>>(`/invoices?${new URLSearchParams({ status, kind, q, page: String(page) })}`)
      .then(setList)
      .catch((e) => setError(e.message));
  }, [status, kind, q, page]);

  async function draft(d: DueItem) {
    const key = `${d.applicationId}-${d.commissionId ?? ""}-${d.scheduleId ?? ""}`;
    setBusy(key);
    try {
      const r = await adminApi<{ id: number }>("/invoices/from-due", {
        method: "POST",
        body: { applicationId: d.applicationId, commissionId: d.commissionId, scheduleId: d.scheduleId },
      });
      router.push(`/admin/invoices/${r.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't make the draft.");
      setBusy("");
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Invoices</h1>
          <p>Commission claims to partners and invoices to students. Numbers are given when an invoice is issued.</p>
        </div>
        <Link href="/admin/invoices/new" className="btn btn-primary">
          New invoice
        </Link>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      {stats && (
        <div className="tiles">
          <div className="tile">
            <div className="tile-label">Owed to Kansas</div>
            <div className="tile-value iv-tile">{amounts(stats.stats.outstanding)}</div>
          </div>
          <div className="tile">
            <div className="tile-label">Overdue</div>
            <div className="tile-value iv-tile">{amounts(stats.stats.overdue)}</div>
            {stats.stats.overdueCount > 0 && (
              <button className="link-btn" onClick={() => update({ status: "overdue" })}>
                {stats.stats.overdueCount} invoices →
              </button>
            )}
          </div>
          <div className="tile">
            <div className="tile-label">Received, last 30 days</div>
            <div className="tile-value iv-tile">{amounts(stats.stats.received30)}</div>
          </div>
          <div className="tile">
            <div className="tile-label">Drafts</div>
            <div className="tile-value">{stats.stats.drafts}</div>
            {stats.stats.drafts > 0 && (
              <button className="link-btn" onClick={() => update({ status: "draft" })}>
                Open drafts →
              </button>
            )}
          </div>
        </div>
      )}

      {stats && stats.due.length > 0 && (
        <section className="panel">
          <h2>Ready to invoice</h2>
          <p className="muted">Commissions whose stage has been reached, and planned student payments now due.</p>
          <div className="table-wrap">
            <table>
              <tbody>
                {stats.due.map((d) => {
                  const key = `${d.applicationId}-${d.commissionId ?? ""}-${d.scheduleId ?? ""}`;
                  return (
                    <tr key={key}>
                      <td>
                        <span className="tag">{d.kind === "commission" ? "Commission" : "Student"}</span>
                      </td>
                      <td>
                        <Link href={`/admin/applications/${d.applicationId}#money`}>{d.personName}</Link>
                        {d.partnerName && <span className="sub">{d.partnerName}</span>}
                      </td>
                      <td>
                        {d.description}
                        <span className="sub">
                          {stageLabel(d.stage)} · due {d.since.startsWith("at ") ? `at ${stageLabel(d.since.slice(3))}` : `on ${formatDay(d.since.slice(3))}`}
                        </span>
                      </td>
                      <td className="num">{d.amount != null ? formatMoney(d.currency || "NPR", d.amount) : <span className="pill-warn">Tuition fee missing</span>}</td>
                      <td className="actions">
                        <button className="btn btn-sm btn-primary" disabled={busy === key} onClick={() => draft(d)}>
                          Make draft
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
      )}

      <div className="toolbar">
        <input type="search" placeholder="Number, partner or student" defaultValue={q} onChange={(e) => update({ q: e.target.value })} aria-label="Search invoices" />
        <select aria-label="Status" value={status} onChange={(e) => update({ status: e.target.value })}>
          <option value="">Any status</option>
          <option value="open">Unpaid</option>
          <option value="overdue">Overdue</option>
          {Object.entries(invoiceStatusLabels).map(([k, l]) => (
            <option key={k} value={k}>
              {l}
            </option>
          ))}
        </select>
        <select aria-label="Kind" value={kind} onChange={(e) => update({ kind: e.target.value })}>
          <option value="">Commission and student</option>
          <option value="commission">Commission</option>
          <option value="client">Student</option>
        </select>
      </div>
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Number</th>
              <th>To</th>
              <th>Issued</th>
              <th>Due</th>
              <th className="num">Total</th>
              <th className="num">Still owed</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            {!list ? (
              <tr>
                <td colSpan={7} className="empty">
                  Loading…
                </td>
              </tr>
            ) : list.items.length === 0 ? (
              <tr>
                <td colSpan={7} className="empty">
                  No invoices.
                </td>
              </tr>
            ) : (
              list.items.map((i) => (
                <tr key={i.id}>
                  <td>
                    <Link href={`/admin/invoices/${i.id}`}>
                      <strong>{i.number ?? "Draft"}</strong>
                    </Link>
                  </td>
                  <td>
                    {i.kind === "commission" ? i.partnerName : i.personName || i.billTo.split("\n")[0]}
                    <span className="sub">{i.kind === "commission" ? "Commission" : "Student"}</span>
                  </td>
                  <td>{i.issueDate ? formatDay(i.issueDate) : "—"}</td>
                  <td>{i.dueDate ? formatDay(i.dueDate) : "—"}</td>
                  <td className="num">{formatMoney(i.currency, i.total)}</td>
                  <td className="num">{i.status === "void" ? "—" : formatMoney(i.currency, i.total - i.paid)}</td>
                  <td>
                    <span className={`iv-s iv-${i.overdue ? "overdue" : i.status}`}>{i.overdue ? "Overdue" : invoiceStatusLabels[i.status]}</span>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {list && <Pager page={list.page} pageSize={list.pageSize} total={list.total} onPage={(p) => update({ page: String(p) })} />}

      {can(user, "invoices.manage|settings.manage") && <InvoiceSettings />}
    </>
  );
}

function InvoiceSettings() {
  const [s, setS] = useState<InvoicingSettings | null>(null);
  const [open, setOpen] = useState(false);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState("");
  useEffect(() => {
    if (open && !s)
      adminApi<{ invoicing: InvoicingSettings }>("/invoicing-settings")
        .then((d) => setS(d.invoicing))
        .catch(() => {});
  }, [open, s]);
  return (
    <section className="panel">
      <button className="link-btn" onClick={() => setOpen(!open)}>
        {open ? "Hide" : "Show"} invoice settings (number prefix, PAN/VAT, bank details)
      </button>
      {open && s && (
        <form
          className="vp-form"
          onSubmit={async (e) => {
            e.preventDefault();
            setFields({});
            setMsg("");
            try {
              const d = await adminApi<{ invoicing: InvoicingSettings }>("/invoicing-settings", { method: "PUT", body: s });
              setS(d.invoicing);
              setMsg("Saved.");
            } catch (err) {
              if (err instanceof AdminApiError) setFields(err.fields);
            }
          }}
        >
          <div className="form-row">
            <div className="field">
              <label htmlFor="is-prefix">Number prefix</label>
              <input id="is-prefix" value={s.prefix} onChange={(e) => setS({ ...s, prefix: e.target.value.toUpperCase() })} />
              {fields.prefix && <span className="field-error">{fields.prefix}</span>}
              <small className="muted">
                Next invoice: {s.prefix}-{new Date().getFullYear()}-0001 onwards
              </small>
            </div>
            <div className="field">
              <label htmlFor="is-tax">PAN / VAT number</label>
              <input id="is-tax" value={s.taxNumber} onChange={(e) => setS({ ...s, taxNumber: e.target.value })} placeholder="As registered with the IRD" />
            </div>
            <div className="field">
              <label htmlFor="is-due">Pay within (days)</label>
              <input id="is-due" type="number" min={0} max={365} value={s.dueDays} onChange={(e) => setS({ ...s, dueDays: Number(e.target.value) })} />
            </div>
          </div>
          <div className="field">
            <label htmlFor="is-bank">Bank details (printed on invoices)</label>
            <textarea id="is-bank" rows={3} value={s.bankDetails} onChange={(e) => setS({ ...s, bankDetails: e.target.value })} />
          </div>
          <div className="field">
            <label htmlFor="is-foot">Footer</label>
            <input id="is-foot" value={s.footer} onChange={(e) => setS({ ...s, footer: e.target.value })} />
          </div>
          <div className="vp-actions">
            <button className="btn btn-primary btn-sm">Save settings</button>
            {msg && <span className="saved-note">{msg}</span>}
          </div>
        </form>
      )}
    </section>
  );
}
