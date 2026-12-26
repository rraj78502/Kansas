"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import Icon from "@/components/Icon";
import {
  adminApi,
  can,
  formatBudget,
  formatDateTime,
  formatDay,
  formatMonth,
  interestStatuses,
  interestStatusLabel,
  sourceLabel,
  stageLabel,
  statusLabel,
  todayNepal,
  type Application,
  type Enquiry,
  type HistoryEvent,
  type Interest,
  type Owner,
  type Quotation,
  type QuoteTemplate,
  type Service,
  formatNpr,
  quoteStatusLabels,
} from "@/lib/admin";
import InterestForm, { type InterestDraft } from "./InterestForm";

type Person = { interests: Interest[]; applications: Application[]; enquiries: Enquiry[]; quotations: Quotation[] };
type Lists = { services: Service[]; owners: Owner[]; dropReasons: string[] };

/** Loads the services and staff lists once per page. */
export function useInterestLists() {
  const [lists, setLists] = useState<Lists | null>(null);
  useEffect(() => {
    Promise.all([adminApi<{ items: Service[] }>("/services"), adminApi<{ items: Owner[]; dropReasons: string[] }>("/owners")])
      .then(([s, o]) => setLists({ services: s.items, owners: o.items, dropReasons: o.dropReasons }))
      .catch(() => setLists({ services: [], owners: [], dropReasons: [] }));
  }, []);
  return lists;
}

/** "What they want": every interest of the person behind an enquiry, their applications and other enquiries. */
export default function InterestsPanel({ enquiryId, onConverted }: { enquiryId: number; onConverted?: () => void }) {
  const { user } = useAdmin();
  const lists = useInterestLists();
  const [person, setPerson] = useState<Person | null>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);

  const load = useCallback(() => {
    adminApi<Person>(`/enquiries/${enquiryId}/person`)
      .then(setPerson)
      .catch((e) => setError(e.message));
  }, [enquiryId]);
  useEffect(load, [load]);

  async function add(d: InterestDraft) {
    await adminApi("/interests", { method: "POST", body: { ...d, enquiryId } });
    setAdding(false);
    load();
  }

  return (
    <section className="panel in-panel" aria-labelledby="in-title">
      <div className="panel-head">
        <h2 id="in-title">What they want</h2>
        {!adding && (
          <button className="btn btn-primary btn-sm" onClick={() => setAdding(true)}>
            + Add interest
          </button>
        )}
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {adding && lists && (
        <InterestForm lists={lists} submitLabel="Add interest" onSave={add} onCancel={() => setAdding(false)} />
      )}
      {!person || !lists ? (
        <p className="muted">Loading…</p>
      ) : person.interests.length === 0 && !adding ? (
        <p className="muted">
          Nothing recorded yet. Add what this person wants (for example Student Visa · Australia · Master&apos;s · Feb intake) so the team can follow up.
        </p>
      ) : (
        <div className="in-list">
          {person.interests.map((i) => (
            <InterestCard
              key={i.id}
              interest={i}
              lists={lists}
              canConvert={can(user, "applications.manage")}
              canQuote={can(user, "quotations.manage")}
              quotes={(person.quotations ?? []).filter((q) => q.interestId === i.id)}
              onChange={load}
              onConverted={() => (load(), onConverted?.())}
            />
          ))}
        </div>
      )}

      {person && person.applications.length > 0 && (
        <>
          <h3 className="in-sub">Applications</h3>
          <ul className="in-links">
            {person.applications.map((a) => (
              <li key={a.id}>
                <Link href={`/admin/applications/${a.id}`}>
                  {[a.serviceName, a.country, a.university || a.course].filter(Boolean).join(" · ")}
                </Link>
                <span className="tag">{stageLabel(a.stage)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
      {person && person.enquiries.length > 0 && (
        <>
          <h3 className="in-sub">Their other enquiries</h3>
          <ul className="in-links">
            {person.enquiries.map((e) => (
              <li key={e.id}>
                <Link href={`/admin/enquiries/${e.id}`}>{e.formName || sourceLabel(e.source)}</Link>
                <span className="muted">
                  {formatDateTime(e.createdAt)} · {statusLabel(e.status)}
                </span>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

function InterestCard({
  interest: i,
  lists,
  canConvert,
  canQuote,
  quotes,
  onChange,
  onConverted,
}: {
  interest: Interest;
  lists: Lists;
  canConvert: boolean;
  canQuote: boolean;
  quotes: Quotation[];
  onChange: () => void;
  onConverted: () => void;
}) {
  const [quoting, setQuoting] = useState(false);
  const [editing, setEditing] = useState(false);
  const [dropping, setDropping] = useState(false);
  const [reason, setReason] = useState("");
  const [history, setHistory] = useState<HistoryEvent[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const closed = i.status === "converted" || i.status === "dropped";
  const overdue = !closed && i.nextFollowUp && i.nextFollowUp < todayNepal();

  async function patch(body: Record<string, unknown>) {
    setBusy(true);
    setError("");
    try {
      await adminApi(`/interests/${i.id}`, { method: "PATCH", body });
      setHistory(null);
      onChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't save.");
    } finally {
      setBusy(false);
    }
  }

  async function convert() {
    setBusy(true);
    setError("");
    try {
      await adminApi(`/interests/${i.id}/convert`, { method: "POST", body: {} });
      onConverted();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't convert.");
      setBusy(false);
    }
  }

  async function showHistory() {
    if (history) return setHistory(null);
    const r = await adminApi<{ items: HistoryEvent[] }>(`/interests/${i.id}/events`).catch(() => ({ items: [] }));
    setHistory(r.items);
  }

  if (editing)
    return (
      <div className="in-card">
        <InterestForm
          lists={lists}
          initial={i}
          submitLabel="Save"
          onSave={async (d) => {
            await adminApi(`/interests/${i.id}`, { method: "PATCH", body: { ...d, confirm: true } });
            setEditing(false);
            onChange();
          }}
          onCancel={() => setEditing(false)}
        />
      </div>
    );

  return (
    <article className={`in-card${closed ? " in-closed" : ""}`} aria-label={i.serviceName}>
      <div className="in-head">
        <div>
          <strong className="in-title">
            {i.serviceName}
            {i.country && ` · ${i.country}`}
          </strong>
          <div className="in-facts">
            {[i.studyLevel, i.course, i.university, i.intake && `${formatMonth(i.intake)} intake`, formatBudget(i.budgetNpr)]
              .filter(Boolean)
              .join(" · ") || <span className="muted">No details yet</span>}
          </div>
        </div>
        <div className="in-badges">
          {i.autoCreated && !closed && (
            <span className="pill-warn" title="Made automatically from a website form. Check it with the person.">
              Check
            </span>
          )}
          {i.priority === "high" && <span className="tag in-high">High priority</span>}
          <span className={`badge in-st-${i.status}`}>{interestStatusLabel(i.status)}</span>
        </div>
      </div>

      {i.notes && <p className="in-notes">{i.notes}</p>}
      {i.status === "dropped" && i.dropReason && <p className="muted">Dropped: {i.dropReason}</p>}

      {!closed && (
        <div className="in-controls">
          <label>
            <span>Status</span>
            <select
              value={i.status}
              disabled={busy}
              onChange={(e) => (e.target.value === "dropped" ? setDropping(true) : patch({ status: e.target.value }))}
            >
              {interestStatuses
                .filter((s) => s.value !== "converted")
                .map((s) => (
                  <option key={s.value} value={s.value}>
                    {s.label}
                  </option>
                ))}
            </select>
          </label>
          <label>
            <span>Owner</span>
            <select value={i.ownerId ?? 0} disabled={busy} onChange={(e) => patch({ ownerId: Number(e.target.value) })}>
              <option value={0}>Nobody yet</option>
              {lists.owners.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>Next follow-up{overdue && <em className="in-overdue"> overdue</em>}</span>
            <input
              type="date"
              value={i.nextFollowUp ?? ""}
              disabled={busy}
              className={overdue ? "in-late" : ""}
              onChange={(e) => patch({ nextFollowUp: e.target.value })}
            />
          </label>
        </div>
      )}
      {closed && i.status === "converted" && i.applicationId && (
        <p>
          <Link href={`/admin/applications/${i.applicationId}`}>Open the application</Link>
        </p>
      )}

      {dropping && (
        <div className="in-drop">
          <label htmlFor={`drop-${i.id}`}>Why was it dropped?</label>
          <select id={`drop-${i.id}`} value={reason} onChange={(e) => setReason(e.target.value)}>
            <option value="">Choose a reason…</option>
            {lists.dropReasons.map((r) => (
              <option key={r}>{r}</option>
            ))}
          </select>
          <button className="btn btn-sm btn-danger" disabled={!reason || busy} onClick={() => patch({ status: "dropped", dropReason: reason }).then(() => setDropping(false))}>
            Drop interest
          </button>
          <button className="link-btn" onClick={() => setDropping(false)}>
            Cancel
          </button>
        </div>
      )}
      {error && <div className="alert alert-error">{error}</div>}

      <div className="in-actions">
        {i.autoCreated && !closed && (
          <button className="btn btn-sm btn-light" disabled={busy} onClick={() => patch({ confirm: true })}>
            <Icon name="check" size={14} /> Looks right
          </button>
        )}
        {!closed && (
          <button className="btn btn-sm btn-light" onClick={() => setEditing(true)}>
            Edit
          </button>
        )}
        {i.status === "dropped" && (
          <button className="btn btn-sm btn-light" disabled={busy} onClick={() => patch({ status: "interested" })}>
            Reopen
          </button>
        )}
        {canQuote && i.status !== "dropped" && (
          <button className="btn btn-sm btn-light" onClick={() => setQuoting((v) => !v)} aria-expanded={quoting}>
            <Icon name="wallet" size={14} /> Quote
          </button>
        )}
        {canConvert && !closed && (
          <button className="btn btn-primary btn-sm" disabled={busy} onClick={convert}>
            Convert to application
          </button>
        )}
        <button className="link-btn" onClick={showHistory}>
          {history ? "Hide history" : "History"}
        </button>
        {i.ownerName && <span className="muted in-owner">Owner: {i.ownerName}</span>}
      </div>
      {quoting && <StartQuote interest={i} onCancel={() => setQuoting(false)} />}
      {quotes.length > 0 && (
        <ul className="in-quotes" aria-label="Quotes for this interest">
          {quotes.map((q) => (
            <li key={q.id}>
              <Link href={`/admin/quotations/${q.id}`}>{q.title}</Link>
              <span className="muted">{q.totalNpr != null ? formatNpr(q.totalNpr) : "Draft"}</span>
              <span className={`badge qs-${q.status}`}>{quoteStatusLabels[q.status]}</span>
              {q.viewCount > 0 && <span className="muted">opened {q.viewCount}×</span>}
              {q.response === "question" && !q.replyHandled && <span className="pill-warn">Question</span>}
            </li>
          ))}
        </ul>
      )}
      {history && <HistoryList items={history} />}
    </article>
  );
}

export function HistoryList({ items, nobody = "The system" }: { items: HistoryEvent[]; nobody?: string }) {
  if (!items.length) return <p className="muted in-history">No changes yet.</p>;
  const show = (field: string, v: string) =>
    !v ? "—" : field === "status" ? interestStatusLabel(v) : field === "stage" ? stageLabel(v) : field === "follow-up" ? formatDay(v) : field === "intake" ? formatMonth(v) : v;
  return (
    <ol className="in-history">
      {items.map((e, n) => (
        <li key={n}>
          <span className="muted">{formatDateTime(e.at)}</span> {e.by || nobody} changed <strong>{e.field}</strong> from {show(e.field, e.old)} to {show(e.field, e.new)}
        </li>
      ))}
    </ol>
  );
}

/** Picks a template (matching ones first) and starts a draft quote for an interest. */
function StartQuote({ interest: i, onCancel }: { interest: Interest; onCancel: () => void }) {
  const router = useRouter();
  const [templates, setTemplates] = useState<QuoteTemplate[] | null>(null);
  const [pick, setPick] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<{ items: QuoteTemplate[] }>("/quote-templates?active=1")
      .then((r) => {
        const score = (t: QuoteTemplate) =>
          (t.serviceId === i.serviceId ? 2 : 0) +
          (t.country && i.country && (t.country.toLowerCase() === i.country.toLowerCase() || i.country.toLowerCase().includes(t.country.toLowerCase())) ? 2 : 0) +
          (t.studyLevel && t.studyLevel === i.studyLevel ? 1 : 0);
        const list = [...r.items].sort((a, b) => score(b) - score(a));
        setTemplates(list);
        if (list[0] && score(list[0]) > 0) setPick(list[0].id);
      })
      .catch(() => setTemplates([]));
  }, [i]);

  async function start() {
    setBusy(true);
    setError("");
    try {
      const r = await adminApi<{ quotation: { id: number } }>("/quotations", { method: "POST", body: { interestId: i.id, templateId: pick } });
      router.push(`/admin/quotations/${r.quotation.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't start the quote.");
      setBusy(false);
    }
  }

  return (
    <div className="in-drop qe-start">
      <label htmlFor={`qt-${i.id}`}>Start from</label>
      <select id={`qt-${i.id}`} value={pick} onChange={(e) => setPick(Number(e.target.value))} disabled={!templates}>
        <option value={0}>A blank quote</option>
        {templates?.map((t) => (
          <option key={t.id} value={t.id}>
            {t.name}
          </option>
        ))}
      </select>
      <button className="btn btn-sm btn-primary" disabled={busy || !templates} onClick={start}>
        {busy ? "Starting…" : "Start quote"}
      </button>
      <button className="link-btn" onClick={onCancel}>
        Cancel
      </button>
      {templates && templates.length === 0 && <span className="muted">No templates are switched on yet.</span>}
      {error && <div className="alert alert-error">{error}</div>}
    </div>
  );
}
