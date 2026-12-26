"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import ItemsEditor from "@/components/admin/quotes/ItemsEditor";
import Icon from "@/components/Icon";
import {
  AdminApiError,
  adminApi,
  formatDateTime,
  formatDay,
  formatMonth,
  formatNpr,
  quoteCurrencies,
  quoteKindLabels,
  quoteLink,
  quoteStatusLabels,
  quoteTotals,
  type ExchangeRate,
  type HistoryEvent,
  type PersonRef,
  type Quotation,
  type Service,
} from "@/lib/admin";

type Detail = { quotation: Quotation; events: HistoryEvent[]; rates: ExchangeRate[]; person: PersonRef | null };

export default function QuotationPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [data, setData] = useState<Detail | null>(null);
  const [services, setServices] = useState<Service[]>([]);
  const [error, setError] = useState("");

  const load = useCallback(() => {
    adminApi<Detail>(`/quotations/${id}`)
      .then((d) => (setData(d), setError("")))
      .catch((e) => setError(e.message));
  }, [id]);
  useEffect(load, [load]);
  useEffect(() => {
    adminApi<{ items: Service[] }>("/services")
      .then((r) => setServices(r.items.filter((s) => s.active)))
      .catch(() => {});
  }, []);

  if (error && !data) return <div className="alert alert-error">{error}</div>;
  if (!data) return <div className="loading">Loading…</div>;
  const q = data.quotation;
  return (
    <>
      <div className="admin-head">
        <div>
          <p className="crumbs">
            <Link href="/admin/quotations">Quotations</Link>
            {data.person && (
              <>
                {" · "}
                <Link href={`/admin/enquiries/${q.enquiryId ?? data.person.enquiryId}`}>{data.person.name || "The enquiry"}</Link>
              </>
            )}
          </p>
          <h1>
            {q.title} <span className={`badge qs-${q.status}`}>{quoteStatusLabels[q.status]}</span>
          </h1>
          <p>
            {[q.serviceName, q.country].filter(Boolean).join(" · ") || "Not linked to an interest"}
            {q.revision > 1 && ` · revision ${q.revision}`}
            {q.createdByName && ` · made by ${q.createdByName}`}
          </p>
        </div>
        <Link className="btn btn-light" href={`/admin/quotations/${q.id}/preview`} target="_blank">
          <Icon name="external" size={16} /> Preview as the lead
        </Link>
      </div>
      {q.status === "draft" ? (
        <DraftEditor key={q.updatedAt} detail={data} services={services} onSaved={load} onDeleted={() => router.push("/admin/quotations")} />
      ) : (
        <SentView detail={data} onChange={load} onRevised={(nid) => router.push(`/admin/quotations/${nid}`)} />
      )}
      <section className="panel">
        <h2>History</h2>
        <QuoteHistory items={data.events} />
      </section>
    </>
  );
}

function BudgetCheck({ total, budget }: { total: number; budget: number | null }) {
  if (budget == null) return <span className="muted">No budget recorded on the interest.</span>;
  const diff = total - budget;
  return diff <= 0 ? (
    <span className="qe-fit">✓ Within budget ({formatNpr(budget)})</span>
  ) : (
    <span className="qe-over">
      {formatNpr(diff)} over budget ({formatNpr(budget)})
    </span>
  );
}

function DraftEditor({
  detail,
  services,
  onSaved,
  onDeleted,
}: {
  detail: Detail;
  services: Service[];
  onSaved: () => void;
  onDeleted: () => void;
}) {
  const q = detail.quotation;
  const [d, setD] = useState({
    title: q.title,
    university: q.university,
    intake: q.intake ?? "",
    intro: q.intro,
    terms: q.terms,
    validUntil: q.validUntil ?? "",
    items: q.items,
  });
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const rates = useMemo(
    () => Object.fromEntries(detail.rates.filter((r) => r.nprPerUnit).map((r) => [r.currency, r.nprPerUnit as number])),
    [detail.rates],
  );
  const totals = quoteTotals(d.items, rates);
  const change = (c: Partial<typeof d>) => (setD({ ...d, ...c }), setDirty(true));

  async function save(thenSend: boolean) {
    setBusy(true);
    setError("");
    setFields({});
    try {
      await adminApi(`/quotations/${q.id}`, { method: "PUT", body: d });
      setDirty(false);
      if (thenSend) await adminApi(`/quotations/${q.id}/send`, { method: "POST", body: {} });
      onSaved();
    } catch (e) {
      if (e instanceof AdminApiError) setFields(e.fields);
      setError(e instanceof Error ? e.message : "Couldn't save.");
      if (thenSend) onSaved();
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="panel qe" onSubmit={(e) => (e.preventDefault(), save(false))}>
      {error && (
        <div className="alert alert-error">
          {error}
          {Object.entries(fields)
            .filter(([k]) => k === "rates" || k === "validUntil" || k === "items")
            .map(([k, v]) => (
              <div key={k}>{v}</div>
            ))}
        </div>
      )}
      <div className="form-row">
        <div className="field">
          <label htmlFor="qe-title">Title the lead sees</label>
          <input id="qe-title" value={d.title} maxLength={120} onChange={(e) => change({ title: e.target.value })} aria-invalid={fields.title ? true : undefined} />
          {fields.title && <span className="field-error">{fields.title}</span>}
        </div>
        <div className="field">
          <label htmlFor="qe-uni">University</label>
          <input id="qe-uni" value={d.university} maxLength={120} onChange={(e) => change({ university: e.target.value })} />
        </div>
      </div>
      <div className="form-row">
        <div className="field">
          <label htmlFor="qe-intake">Intake</label>
          <input id="qe-intake" type="month" value={d.intake} onChange={(e) => change({ intake: e.target.value })} />
        </div>
        <div className="field">
          <label htmlFor="qe-valid">Valid until</label>
          <input id="qe-valid" type="date" value={d.validUntil} onChange={(e) => change({ validUntil: e.target.value })} aria-invalid={fields.validUntil ? true : undefined} />
          {fields.validUntil && <span className="field-error">{fields.validUntil}</span>}
        </div>
      </div>
      <div className="field">
        <label htmlFor="qe-intro">Message at the top (optional)</label>
        <textarea id="qe-intro" rows={2} maxLength={1000} value={d.intro} onChange={(e) => change({ intro: e.target.value })} />
      </div>

      <ItemsEditor
        items={d.items}
        onChange={(items) => change({ items })}
        currencies={quoteCurrencies(detail.rates)}
        services={services}
        rates={rates}
        errors={fields}
      />

      <div className="qe-totals" aria-live="polite">
        <div>
          <span>Estimated total</span>
          <strong>NPR {totals.total.toLocaleString("en-IN")}</strong>
          <span className="muted">{formatNpr(totals.total)}</span>
        </div>
        {totals.optional > 0 && <div className="muted">Optional extras: NPR {totals.optional.toLocaleString("en-IN")}</div>}
        <BudgetCheck total={totals.total} budget={q.budgetNpr} />
        {totals.blank > 0 && <div className="qe-warn">{totals.blank} line(s) still need an amount.</div>}
        {totals.missing.length > 0 && (
          <div className="qe-warn">
            No exchange rate for {totals.missing.join(", ")}. <Link href="/admin/exchange-rates">Set rates</Link>
          </div>
        )}
      </div>

      <div className="field">
        <label htmlFor="qe-terms">Small print (optional)</label>
        <textarea id="qe-terms" rows={2} maxLength={2000} value={d.terms} onChange={(e) => change({ terms: e.target.value })} />
      </div>

      <div className="qe-actions">
        <button type="submit" className="btn btn-light" disabled={busy}>
          {dirty ? "Save draft" : "Saved"}
        </button>
        <button
          type="button"
          className="btn btn-primary"
          disabled={busy || totals.blank > 0 || totals.missing.length > 0 || d.items.length === 0}
          onClick={() => save(true)}
        >
          Send: create the link
        </button>
        <button type="button" className="link-btn danger" onClick={() => setDeleting(true)}>
          Delete draft
        </button>
      </div>
      <p className="hint">Sending locks the quote and today&apos;s exchange rates. To change it afterwards, revise it: the lead keeps the same link.</p>
      {deleting && (
        <ConfirmDialog
          title="Delete this draft?"
          message="The draft and its lines will be removed."
          confirmLabel="Delete draft"
          busyLabel="Deleting…"
          onCancel={() => setDeleting(false)}
          onConfirm={async () => {
            await adminApi(`/quotations/${q.id}`, { method: "DELETE" });
            onDeleted();
          }}
        />
      )}
    </form>
  );
}

/** wa.me wants the full international number; Nepali mobiles are stored as 98XXXXXXXX. */
function waNumber(phone: string) {
  const digits = phone.replace(/\D/g, "");
  return digits.length === 10 && digits.startsWith("9") ? `977${digits}` : digits;
}

function SentView({ detail, onChange, onRevised }: { detail: Detail; onChange: () => void; onRevised: (id: number) => void }) {
  const q = detail.quotation;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState(false);
  const [withdrawing, setWithdrawing] = useState(false);
  const link = q.token && q.status !== "superseded" ? quoteLink(q.token) : "";
  const message = `Hi${detail.person?.name ? ` ${detail.person.name.split(" ")[0]}` : ""}, here is your cost estimate from Kansas Study Consulting: ${link}`;
  const phone = detail.person?.phone ? waNumber(detail.person.phone) : "";

  async function act(path: string, after?: (r: { quotation: { id: number } }) => void) {
    setBusy(true);
    setError("");
    try {
      const r = await adminApi<{ quotation: { id: number } }>(`/quotations/${q.id}/${path}`, { method: "POST", body: {} });
      if (after) after(r);
      else onChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't do that.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {error && <div className="alert alert-error">{error}</div>}
      {q.response && (
        <section className={`panel qe-reply qe-reply-${q.response}`}>
          <h2>
            {q.response === "accepted" ? "The lead wants to go ahead" : q.response === "question" ? "The lead has a question" : "The lead declined"}
          </h2>
          <p className="muted">{q.respondedAt && formatDateTime(q.respondedAt)}</p>
          {q.responseNote && <blockquote>{q.responseNote}</blockquote>}
          <div className="qe-actions">
            {q.response === "accepted" && q.enquiryId && (
              <Link className="btn btn-primary" href={`/admin/enquiries/${q.enquiryId}`}>
                Open the enquiry to convert
              </Link>
            )}
            {phone && (
              <a className="btn btn-light" href={`https://wa.me/${phone}`} target="_blank" rel="noopener noreferrer">
                <Icon name="whatsapp" size={16} /> Reply on WhatsApp
              </a>
            )}
            {!q.replyHandled && q.response !== "declined" && (
              <button className="btn btn-light" disabled={busy} onClick={() => act("handled")}>
                <Icon name="check" size={16} /> Mark as dealt with
              </button>
            )}
            {q.replyHandled && <span className="pill-ok">Dealt with</span>}
          </div>
        </section>
      )}

      {link && q.status !== "revoked" && (
        <section className="panel qe-share">
          <h2>Share with the lead</h2>
          <div className="qe-link">
            <input readOnly value={link} aria-label="Quote link" onFocus={(e) => e.target.select()} />
            <button
              className="btn btn-primary"
              onClick={() => navigator.clipboard.writeText(link).then(() => (setCopied(true), setTimeout(() => setCopied(false), 2000)))}
            >
              {copied ? "Copied" : "Copy link"}
            </button>
          </div>
          <div className="qe-actions">
            <a
              className="btn btn-light"
              href={phone ? `https://wa.me/${phone}?text=${encodeURIComponent(message)}` : `https://wa.me/?text=${encodeURIComponent(message)}`}
              target="_blank"
              rel="noopener noreferrer"
            >
              <Icon name="whatsapp" size={16} /> Send on WhatsApp{phone ? ` to ${detail.person?.phone}` : ""}
            </a>
            <Link className="btn btn-light" href={`/admin/quotations/${q.id}/preview`} target="_blank">
              <Icon name="download" size={16} /> Print or save as PDF
            </Link>
          </div>
          <p className="hint">
            {q.viewCount > 0
              ? `Opened ${q.viewCount} time${q.viewCount === 1 ? "" : "s"}, first on ${formatDateTime(q.firstViewedAt!)}.`
              : "Not opened yet."}{" "}
            Use “Preview as the lead” to check it: opening the link yourself counts as a view.
          </p>
        </section>
      )}

      <section className="panel">
        <h2>What was sent</h2>
        <dl className="qe-facts">
          <div>
            <dt>Sent</dt>
            <dd>{q.sentAt ? `${formatDateTime(q.sentAt)}${q.sentByName ? ` by ${q.sentByName}` : ""}` : "—"}</dd>
          </div>
          <div>
            <dt>Valid until</dt>
            <dd>{formatDay(q.validUntil) || "—"}</dd>
          </div>
          <div>
            <dt>University · intake</dt>
            <dd>{[q.university, formatMonth(q.intake)].filter(Boolean).join(" · ") || "—"}</dd>
          </div>
          <div>
            <dt>Rates used</dt>
            <dd>
              {q.rates && Object.keys(q.rates).length
                ? Object.entries(q.rates)
                    .map(([c, r]) => `1 ${c} = NPR ${r}`)
                    .join(", ") + ` (${formatDay(q.ratesOn)})`
                : "NPR only"}
            </dd>
          </div>
        </dl>
        <table className="qe-sent">
          <tbody>
            {q.items.map((it, n) => (
              <tr key={n}>
                <td>
                  <span className="tag">{quoteKindLabels[it.kind]}</span> {it.label}
                  {it.optional && <span className="sub">Optional extra</span>}
                  {it.paidTo && <span className="sub">Paid to {it.paidTo}</span>}
                </td>
                <td className="num">
                  {it.kind === "discount" ? "− " : ""}
                  {it.currency} {it.amount?.toLocaleString("en-IN")}
                </td>
              </tr>
            ))}
            <tr className="qe-total-row">
              <td>Estimated total</td>
              <td className="num">NPR {q.totalNpr?.toLocaleString("en-IN")}</td>
            </tr>
          </tbody>
        </table>
        <p>
          <BudgetCheck total={q.totalNpr ?? 0} budget={q.budgetNpr} />
        </p>
        {q.status !== "superseded" && (
          <div className="qe-actions">
            <button className="btn btn-primary" disabled={busy} onClick={() => act("revise", (r) => onRevised(r.quotation.id))}>
              Revise (same link)
            </button>
            {q.status !== "revoked" && (
              <button className="link-btn danger" disabled={busy} onClick={() => setWithdrawing(true)}>
                Withdraw
              </button>
            )}
          </div>
        )}
        {q.status === "superseded" && <p className="muted">A newer revision replaced this one. The link shows the newest.</p>}
      </section>
      {withdrawing && (
        <ConfirmDialog
          title="Withdraw this quote?"
          message="The link will stop showing prices and the lead can't reply to it. You can still revise it later."
          confirmLabel="Withdraw"
          busyLabel="Withdrawing…"
          onCancel={() => setWithdrawing(false)}
          onConfirm={async () => {
            setWithdrawing(false);
            await act("revoke");
          }}
        />
      )}
    </>
  );
}

const eventText: Record<string, string> = {
  created: "made the draft",
  sent: "sent it",
  revised: "started a revision",
  viewed: "The lead opened it for the first time",
  accepted: "The lead chose this option",
  declined: "The lead declined",
  question: "The lead asked a question",
  handled: "marked the reply as dealt with",
};

export function QuoteHistory({ items }: { items: HistoryEvent[] }) {
  if (!items.length) return <p className="muted">Nothing yet.</p>;
  return (
    <ol className="in-history">
      {items.map((e, n) => {
        const byLead = ["viewed", "accepted", "declined", "question"].includes(e.field);
        const what =
          e.field === "status"
            ? `changed the status from ${quoteStatusLabels[e.old as keyof typeof quoteStatusLabels] ?? (e.old || "—")} to ${quoteStatusLabels[e.new as keyof typeof quoteStatusLabels] ?? e.new}`
            : (eventText[e.field] ?? e.field);
        return (
          <li key={n}>
            <span className="muted">{formatDateTime(e.at)}</span> {byLead ? what : `${e.by || "The system"} ${what}`}
            {e.field === "question" && e.new && <>: “{e.new}”</>}
            {e.field === "accepted" && e.new && <>: “{e.new}”</>}
          </li>
        );
      })}
    </ol>
  );
}
