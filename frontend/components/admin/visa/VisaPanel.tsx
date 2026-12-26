"use client";

import { useEffect, useState } from "react";
import type { Tools } from "@/lib/content";
import { emptyFunds, fundsSummary, money, npr, ukStatementMaxAgeDays, ukStatementWindow, type FundsInput } from "@/lib/funding";
import {
  AdminApiError,
  adminApi,
  appointmentKindLabel,
  appointmentKinds,
  appointmentStatuses,
  formatDateTime,
  formatDay,
  type DocumentType,
  type NextStep,
  type Visa,
  type VisaAppointment,
  type VisaRequest,
} from "@/lib/admin";

type Resp = { visa: Visa | null; next: NextStep | null; tools: Tools; bring: Record<string, string>; types: DocumentType[] };

const nepalToday = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
// "YYYY-MM-DDTHH:MM" in Nepal time, for <input type="datetime-local">
const nepalLocal = (iso: string) =>
  new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Kathmandu", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })
    .format(new Date(iso))
    .replace(" ", "T");

type ApptForm = { id: number; kind: VisaAppointment["kind"]; startsAt: string; place: string; bring: string; studentNote: string; status: VisaAppointment["status"] };
type ReqForm = { id: number; receivedOn: string; dueOn: string; summary: string; studentText: string; status: VisaRequest["status"]; typeIds: number[] };
type DecisionForm = {
  decision: "granted" | "refused" | "withdrawn";
  decidedOn: string;
  validFrom: string;
  validTo: string;
  enterBy: string;
  conditions: string;
  refusalReason: string;
  reviewPossible: boolean;
  reviewDeadline: string;
};

function Field({ label, error, children }: { label: string; error?: string; children: React.ReactNode }) {
  return (
    <div className="field">
      <label>
        {label}
        {children}
      </label>
      {error && <span className="field-error">{error}</span>}
    </div>
  );
}

/** The visa stage of one application: appointments, requests, funds and the decision. */
export default function VisaPanel({ applicationId, stage, onChange }: { applicationId: number; stage: string; onChange?: () => void }) {
  const [data, setData] = useState<Resp | null>(null);
  const [error, setError] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [appt, setAppt] = useState<ApptForm | null>(null);
  const [req, setReq] = useState<ReqForm | null>(null);
  const [decision, setDecision] = useState<DecisionForm | null>(null);
  const [funds, setFunds] = useState<FundsInput>(emptyFunds);
  const [basics, setBasics] = useState({ lodgedOn: "", plannedLodgeOn: "", reference: "", fundsNote: "", notes: "" });
  const [busy, setBusy] = useState(false);

  const load = () =>
    adminApi<Resp>(`/applications/${applicationId}/visa`)
      .then((d) => {
        setData(d);
        if (d.visa) {
          setFunds({ ...emptyFunds, ...d.visa.funds });
          setBasics({
            lodgedOn: d.visa.lodgedOn ?? "",
            plannedLodgeOn: d.visa.plannedLodgeOn ?? "",
            reference: d.visa.reference,
            fundsNote: d.visa.fundsNote,
            notes: d.visa.notes,
          });
        }
      })
      .catch((e) => setError(e.message));
  useEffect(() => void load(), [applicationId, stage]);

  async function run(fn: () => Promise<unknown>, after?: () => void) {
    setBusy(true);
    setError("");
    setFields({});
    try {
      await fn();
      after?.();
      await load();
      onChange?.();
    } catch (e) {
      if (e instanceof AdminApiError) setFields(e.fields);
      setError(e instanceof Error ? e.message : "Couldn't save.");
    } finally {
      setBusy(false);
    }
  }

  if (!data) return <section className="panel" id="visa">{error ? <div className="alert alert-error">{error}</div> : <p className="muted">Loading visa…</p>}</section>;
  const v = data.visa;

  if (!v) {
    return (
      <section className="panel vp-panel" id="visa">
        <div className="ad-head">
          <h2>Visa</h2>
        </div>
        <p className="muted">The visa record opens by itself at CAS / CoE. Start it now to add appointments or check funds early.</p>
        <button className="btn btn-light" disabled={busy} onClick={() => run(() => adminApi(`/applications/${applicationId}/visa`, { method: "POST" }))}>
          Start visa
        </button>
      </section>
    );
  }

  const vPath = `/visas/${v.id}`;
  const summary = fundsSummary(data.tools, funds);
  const rate = summary ? (summary.currency === "GBP" ? data.tools.rates.gbp : data.tools.rates.aud) : 0;
  const win = funds.scheme === "uk" && basics.plannedLodgeOn ? ukStatementWindow(basics.plannedLodgeOn, data.tools.uk.holdDays) : null;
  const openRequests = v.requests.filter((r) => r.status === "open");
  const today = nepalToday();

  const saveBasics = () =>
    run(() =>
      adminApi(vPath, {
        method: "PUT",
        body: { ...basics, funds },
      }),
    );

  return (
    <section className="panel vp-panel" id="visa">
      <div className="ad-head">
        <h2>Visa</h2>
        <span className="vp-badges">
          {openRequests.length > 0 && <span className="pill-warn">Information requested</span>}
          {v.decision === "granted" && <span className="pill-ok">Granted</span>}
          {v.decision === "refused" && <span className="vp-refused">Refused</span>}
          {v.decision === "withdrawn" && <span className="tag">Withdrawn</span>}
        </span>
      </div>
      {data.next && (
        <p className={`vp-next${data.next.late ? " vp-late" : ""}`}>
          <strong>Next:</strong> {data.next.text}
        </p>
      )}
      {error && <div className="alert alert-error">{error}</div>}

      {/* Lodging */}
      <div className="form-row">
        <Field label="Planned application date" error={fields.plannedLodgeOn}>
          <input type="date" value={basics.plannedLodgeOn} onChange={(e) => setBasics({ ...basics, plannedLodgeOn: e.target.value })} />
        </Field>
        <Field label="Lodged on" error={fields.lodgedOn}>
          <input type="date" value={basics.lodgedOn} max={today} onChange={(e) => setBasics({ ...basics, lodgedOn: e.target.value })} />
        </Field>
        <Field label="Visa reference (staff only)">
          <input value={basics.reference} onChange={(e) => setBasics({ ...basics, reference: e.target.value })} placeholder="GWF… / TRN…" />
        </Field>
      </div>
      {v.lodgedOn && v.stage === "visa_lodged" && (
        <p className="muted">
          Waiting {Math.round((Date.parse(today) - Date.parse(v.lodgedOn)) / 86400000)} days
          {v.usualDays ? ` (usual for ${v.country}: ${v.usualDays} days)` : ""}.
        </p>
      )}

      {/* Appointments */}
      <h3 className="vp-h">Appointments</h3>
      {v.appointments.length === 0 && <p className="muted">None yet.</p>}
      <ul className="vp-list">
        {v.appointments.map((a) => (
          <li key={a.id} className={`vp-appt vp-${a.status}`}>
            <div>
              <strong>{appointmentKindLabel(a.kind)}</strong> · {formatDateTime(a.startsAt)}
              {a.place && ` · ${a.place}`}
              {a.status !== "booked" && <span className="tag">{a.status}</span>}
              {a.status === "booked" && new Date(a.startsAt).getTime() < Date.now() - 12 * 3600e3 && <span className="vp-refused">Missed?</span>}
              {a.bring && <small className="sub">Bring: {a.bring}</small>}
            </div>
            <button
              className="btn btn-sm btn-light"
              onClick={() =>
                setAppt({ id: a.id, kind: a.kind, startsAt: nepalLocal(a.startsAt), place: a.place, bring: a.bring, studentNote: a.studentNote, status: a.status })
              }
            >
              Edit
            </button>
          </li>
        ))}
      </ul>
      {!appt && (
        <button className="btn btn-sm btn-light" onClick={() => setAppt({ id: 0, kind: "biometrics", startsAt: "", place: "", bring: data.bring.biometrics ?? "", studentNote: "", status: "booked" })}>
          Add appointment
        </button>
      )}
      {appt && (
        <form
          className="vp-form"
          onSubmit={(e) => {
            e.preventDefault();
            run(
              () => {
                const { id, ...body } = appt;
                return adminApi(id ? `/visa-appointments/${id}` : `${vPath}/appointments`, { method: id ? "PUT" : "POST", body });
              },
              () => setAppt(null),
            );
          }}
        >
          <div className="form-row">
            <Field label="Kind" error={fields.kind}>
              <select
                value={appt.kind}
                onChange={(e) => {
                  const kind = e.target.value as ApptForm["kind"];
                  setAppt({ ...appt, kind, bring: !appt.bring || appt.bring === data.bring[appt.kind] ? data.bring[kind] ?? "" : appt.bring });
                }}
              >
                {appointmentKinds.map((k) => (
                  <option key={k.value} value={k.value}>
                    {k.label}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="Date and time (Nepal)" error={fields.startsAt}>
              <input type="datetime-local" value={appt.startsAt} onChange={(e) => setAppt({ ...appt, startsAt: e.target.value })} />
            </Field>
            {appt.id > 0 && (
              <Field label="Status" error={fields.status}>
                <select value={appt.status} onChange={(e) => setAppt({ ...appt, status: e.target.value as ApptForm["status"] })}>
                  {appointmentStatuses.map((s) => (
                    <option key={s} value={s}>
                      {s}
                    </option>
                  ))}
                </select>
              </Field>
            )}
          </div>
          <Field label="Place">
            <input value={appt.place} onChange={(e) => setAppt({ ...appt, place: e.target.value })} placeholder="e.g. the visa centre's address" />
          </Field>
          <Field label="What to bring (the student sees this)">
            <textarea rows={2} value={appt.bring} onChange={(e) => setAppt({ ...appt, bring: e.target.value })} />
          </Field>
          <Field label="Note for the student">
            <input value={appt.studentNote} onChange={(e) => setAppt({ ...appt, studentNote: e.target.value })} />
          </Field>
          <div className="vp-actions">
            <button className="btn btn-primary btn-sm" disabled={busy}>
              Save appointment
            </button>
            <button type="button" className="btn btn-light btn-sm" onClick={() => setAppt(null)}>
              Cancel
            </button>
            {appt.id > 0 && (
              <button
                type="button"
                className="link-btn vp-del"
                onClick={() => window.confirm("Remove this appointment?") && run(() => adminApi(`/visa-appointments/${appt.id}`, { method: "DELETE" }), () => setAppt(null))}
              >
                Remove
              </button>
            )}
          </div>
        </form>
      )}

      {/* Requests */}
      <h3 className="vp-h">Requests from the visa office</h3>
      {v.requests.length === 0 && <p className="muted">None.</p>}
      <ul className="vp-list">
        {v.requests.map((r) => (
          <li key={r.id} className={`vp-req${r.status === "open" && r.dueOn < today ? " vp-late" : ""}`}>
            <div>
              <strong>Due {formatDay(r.dueOn)}</strong> · {r.summary}
              <span className="tag">{r.status === "open" ? "open" : `${r.status}${r.answeredOn ? " " + formatDay(r.answeredOn) : ""}`}</span>
              {r.typeNames.length > 0 && <small className="sub">Documents: {r.typeNames.join(", ")}</small>}
              {r.studentText && <small className="sub">Student sees: “{r.studentText}”</small>}
            </div>
            <span className="vp-actions">
              {r.status === "open" && (
                <button
                  className="btn btn-sm btn-primary"
                  disabled={busy}
                  onClick={() => run(() => adminApi(`/visa-requests/${r.id}`, { method: "PUT", body: { receivedOn: r.receivedOn, dueOn: r.dueOn, summary: r.summary, studentText: r.studentText, typeIds: r.typeIds, status: "answered", answeredOn: today } }))}
                >
                  Mark answered
                </button>
              )}
              <button
                className="btn btn-sm btn-light"
                onClick={() =>
                  setReq({ id: r.id, receivedOn: r.receivedOn, dueOn: r.dueOn, summary: r.summary, studentText: r.studentText, status: r.status, typeIds: r.typeIds })
                }
              >
                Edit
              </button>
            </span>
          </li>
        ))}
      </ul>
      {!req && (
        <button className="btn btn-sm btn-light" onClick={() => setReq({ id: 0, receivedOn: today, dueOn: "", summary: "", studentText: "", status: "open", typeIds: [] })}>
          Add request
        </button>
      )}
      {req && (
        <form
          className="vp-form"
          onSubmit={(e) => {
            e.preventDefault();
            const { id, ...body } = req;
            run(() => adminApi(id ? `/visa-requests/${id}` : `${vPath}/requests`, { method: id ? "PUT" : "POST", body }), () => setReq(null));
          }}
        >
          <div className="form-row">
            <Field label="Received on" error={fields.receivedOn}>
              <input type="date" value={req.receivedOn} max={today} onChange={(e) => setReq({ ...req, receivedOn: e.target.value })} />
            </Field>
            <Field label="Deadline (from the letter)" error={fields.dueOn}>
              <input type="date" value={req.dueOn} onChange={(e) => setReq({ ...req, dueOn: e.target.value })} />
            </Field>
            {req.id > 0 && (
              <Field label="Status">
                <select value={req.status} onChange={(e) => setReq({ ...req, status: e.target.value as ReqForm["status"] })}>
                  <option value="open">open</option>
                  <option value="answered">answered</option>
                  <option value="closed">closed</option>
                </select>
              </Field>
            )}
          </div>
          <Field label="What was asked (staff)" error={fields.summary}>
            <input value={req.summary} onChange={(e) => setReq({ ...req, summary: e.target.value })} />
          </Field>
          <Field label="What the student should do (they see this)">
            <textarea rows={2} value={req.studentText} onChange={(e) => setReq({ ...req, studentText: e.target.value })} />
          </Field>
          <fieldset className="vp-types">
            <legend>Documents to ask the student for {fields.typeIds && <span className="field-error">{fields.typeIds}</span>}</legend>
            {data.types
              .filter((t) => t.active)
              .map((t) => (
                <label key={t.id} className="check-row">
                  <input
                    type="checkbox"
                    checked={req.typeIds.includes(t.id)}
                    onChange={(e) => setReq({ ...req, typeIds: e.target.checked ? [...req.typeIds, t.id] : req.typeIds.filter((x) => x !== t.id) })}
                  />{" "}
                  {t.name}
                </label>
              ))}
          </fieldset>
          <p className="muted vp-hint">An approved document you tick here goes back to “please send a new copy”, with this request as the reason.</p>
          <div className="vp-actions">
            <button className="btn btn-primary btn-sm" disabled={busy}>
              Save request
            </button>
            <button type="button" className="btn btn-light btn-sm" onClick={() => setReq(null)}>
              Cancel
            </button>
          </div>
        </form>
      )}

      {/* Funds */}
      <h3 className="vp-h">Funds</h3>
      <div className="form-row">
        <Field label="Rules" error={fields.funds}>
          <select value={funds.scheme} onChange={(e) => setFunds({ ...funds, scheme: e.target.value as FundsInput["scheme"] })}>
            <option value="">Notes only</option>
            <option value="uk">UK Student visa</option>
            <option value="au">Australia student visa</option>
          </select>
        </Field>
        {funds.scheme === "uk" && (
          <>
            <Field label="Course fee (first year, £)">
              <input type="number" min={0} value={funds.fee || ""} onChange={(e) => setFunds({ ...funds, fee: Number(e.target.value) })} />
            </Field>
            <Field label="Already paid (£)">
              <input type="number" min={0} value={funds.paid || ""} onChange={(e) => setFunds({ ...funds, paid: Number(e.target.value) })} />
            </Field>
            <Field label="Months of living costs">
              <input type="number" min={1} max={data.tools.uk.maxMonths} value={funds.months || ""} onChange={(e) => setFunds({ ...funds, months: Number(e.target.value) })} />
            </Field>
          </>
        )}
        {funds.scheme === "au" && (
          <>
            <Field label="First year's fees (A$)">
              <input type="number" min={0} value={funds.auFee || ""} onChange={(e) => setFunds({ ...funds, auFee: Number(e.target.value) })} />
            </Field>
            <Field label="Travel (A$)">
              <input type="number" min={0} value={funds.travel || ""} onChange={(e) => setFunds({ ...funds, travel: Number(e.target.value) })} />
            </Field>
            <Field label="Children coming">
              <input type="number" min={0} max={10} value={funds.children || 0} onChange={(e) => setFunds({ ...funds, children: Number(e.target.value) })} />
            </Field>
          </>
        )}
      </div>
      {funds.scheme === "uk" && (
        <label className="check-row">
          <input type="checkbox" checked={funds.london} onChange={(e) => setFunds({ ...funds, london: e.target.checked })} /> Studying in London
        </label>
      )}
      {funds.scheme === "au" && (
        <label className="check-row">
          <input type="checkbox" checked={funds.partner} onChange={(e) => setFunds({ ...funds, partner: e.target.checked })} /> Partner coming
        </label>
      )}
      {summary && (
        <div className="vp-funds">
          <strong>
            To show: {money(summary.currency, summary.total)}
            {rate > 0 && <small> ≈ {npr(summary.total * rate)}</small>}
          </strong>
          <ul>
            {summary.lines.map(([l, n]) => (
              <li key={l}>
                {l}: {money(summary.currency, n)}
              </li>
            ))}
          </ul>
          {win && (
            <p>
              Held {data.tools.uk.holdDays} days in a row, ending on or after {formatDay(win.earliestEnd)} (within {ukStatementMaxAgeDays} days of applying on{" "}
              {formatDay(basics.plannedLodgeOn)}). For example {formatDay(win.from)} to {formatDay(win.to)}.
            </p>
          )}
          {funds.scheme === "uk" && !basics.plannedLodgeOn && <p className="muted">Add the planned application date to see the statement dates.</p>}
          <a href={summary.sourceUrl} target="_blank" rel="noopener noreferrer">
            Official rules
          </a>
        </div>
      )}
      <Field label="Funds notes (staff only)">
        <textarea rows={2} value={basics.fundsNote} onChange={(e) => setBasics({ ...basics, fundsNote: e.target.value })} placeholder="Bank, account holder, sponsor, loan letter…" />
      </Field>
      <div className="vp-actions">
        <button className="btn btn-primary btn-sm" disabled={busy} onClick={saveBasics}>
          Save visa details
        </button>
        {v.fundsCheckedAt ? (
          <>
            <span className="pill-ok">
              Funds checked by {v.fundsCheckedBy || "staff"}, {formatDateTime(v.fundsCheckedAt)}
            </span>
            <button className="link-btn" disabled={busy} onClick={() => run(() => adminApi(vPath, { method: "PUT", body: { fundsChecked: false } }))}>
              Undo
            </button>
          </>
        ) : (
          <button className="btn btn-light btn-sm" disabled={busy} onClick={() => run(() => adminApi(vPath, { method: "PUT", body: { ...basics, funds, fundsChecked: true } }))}>
            Mark funds checked
          </button>
        )}
      </div>

      {/* Decision */}
      <h3 className="vp-h">Decision</h3>
      {v.decision ? (
        <div className={`vp-decision vp-d-${v.decision}`}>
          <strong>
            {v.decision === "granted" ? "Granted" : v.decision === "refused" ? "Refused" : "Withdrawn"} on {formatDay(v.decidedOn)}
          </strong>
          {v.decision === "granted" && (
            <p>
              {v.validFrom && `Valid ${formatDay(v.validFrom)} to ${formatDay(v.validTo)}. `}
              {v.enterBy && `Enter by ${formatDay(v.enterBy)}. `}
              {v.conditions}
            </p>
          )}
          {v.decision === "refused" && (
            <p>
              Reason (staff only): {v.refusalReason}
              {v.reviewPossible && ` · Review possible${v.reviewDeadline ? ` by ${formatDay(v.reviewDeadline)}` : ""}`}
            </p>
          )}
        </div>
      ) : (
        <p className="muted">Record the decision from the letter. The stage moves with it.</p>
      )}
      {!decision && (
        <span className="vp-actions">
          {(["granted", "refused", "withdrawn"] as const).map((d) => (
            <button
              key={d}
              className="btn btn-sm btn-light"
              onClick={() =>
                setDecision({
                  decision: d,
                  decidedOn: today,
                  validFrom: v.validFrom ?? "",
                  validTo: v.validTo ?? "",
                  enterBy: v.enterBy ?? "",
                  conditions: v.conditions,
                  refusalReason: "",
                  reviewPossible: false,
                  reviewDeadline: "",
                })
              }
            >
              {d === "granted" ? "Visa granted" : d === "refused" ? "Visa refused" : "Application withdrawn"}
            </button>
          ))}
        </span>
      )}
      {decision && (
        <form
          className="vp-form"
          onSubmit={(e) => {
            e.preventDefault();
            run(() => adminApi(`${vPath}/decision`, { method: "POST", body: decision }), () => setDecision(null));
          }}
        >
          <h4>{decision.decision === "granted" ? "Visa granted" : decision.decision === "refused" ? "Visa refused" : "Application withdrawn"}</h4>
          <div className="form-row">
            <Field label="Decision date" error={fields.decidedOn}>
              <input type="date" value={decision.decidedOn} max={today} onChange={(e) => setDecision({ ...decision, decidedOn: e.target.value })} />
            </Field>
            {decision.decision === "granted" && (
              <>
                <Field label="Valid from" error={fields.validFrom}>
                  <input type="date" value={decision.validFrom} onChange={(e) => setDecision({ ...decision, validFrom: e.target.value })} />
                </Field>
                <Field label="Valid to" error={fields.validTo}>
                  <input type="date" value={decision.validTo} onChange={(e) => setDecision({ ...decision, validTo: e.target.value })} />
                </Field>
                <Field label="Enter by" error={fields.enterBy}>
                  <input type="date" value={decision.enterBy} onChange={(e) => setDecision({ ...decision, enterBy: e.target.value })} />
                </Field>
              </>
            )}
          </div>
          {decision.decision === "granted" && (
            <Field label="Conditions (the student sees these)">
              <textarea rows={2} value={decision.conditions} onChange={(e) => setDecision({ ...decision, conditions: e.target.value })} placeholder="As written on the visa or grant letter" />
            </Field>
          )}
          {decision.decision === "refused" && (
            <>
              <Field label="Reason in the letter (staff only)" error={fields.refusalReason}>
                <textarea rows={3} value={decision.refusalReason} onChange={(e) => setDecision({ ...decision, refusalReason: e.target.value })} />
              </Field>
              <label className="check-row">
                <input type="checkbox" checked={decision.reviewPossible} onChange={(e) => setDecision({ ...decision, reviewPossible: e.target.checked })} /> The letter
                offers a review or appeal
              </label>
              {decision.reviewPossible && (
                <Field label="Review deadline" error={fields.reviewDeadline}>
                  <input type="date" value={decision.reviewDeadline} onChange={(e) => setDecision({ ...decision, reviewDeadline: e.target.value })} />
                </Field>
              )}
              <p className="muted vp-hint">Managers are told. The student sees only that their counsellor will call them.</p>
            </>
          )}
          <div className="vp-actions">
            <button className="btn btn-primary btn-sm" disabled={busy}>
              Record decision
            </button>
            <button type="button" className="btn btn-light btn-sm" onClick={() => setDecision(null)}>
              Cancel
            </button>
          </div>
        </form>
      )}

      <Field label="Visa notes (staff only)">
        <textarea rows={2} value={basics.notes} onChange={(e) => setBasics({ ...basics, notes: e.target.value })} onBlur={() => basics.notes !== v.notes && saveBasics()} />
      </Field>
    </section>
  );
}
