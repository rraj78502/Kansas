"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import type { Tools } from "@/lib/content";
import { fundsSummary, money, npr, ukStatementMaxAgeDays, ukStatementWindow, type FundsInput } from "@/lib/funding";
import { studentApi } from "@/lib/student";

type Appt = { id: number; kind: string; label: string; startsAt: string; place: string; bring: string; studentNote: string; status: string };
type Req = { id: number; dueOn: string; text: string; documents: string[] };
type VisaApp = {
  applicationId: number;
  country: string;
  university: string;
  stage: string;
  stageKey: string;
  lodgedOn: string | null;
  plannedLodgeOn: string | null;
  appointments: Appt[];
  requests: Req[];
  funds: (FundsInput & { checked: boolean }) | null;
  decision: "" | "granted" | "refused" | "withdrawn";
  decidedOn?: string;
  validFrom?: string;
  validTo?: string;
  enterBy?: string;
  conditions?: string;
  practice: string;
  waiting: boolean;
};
type NextStep = { kind: string; text: string; href: string; due?: string; late?: boolean };
type Resp = { applications: VisaApp[]; next: NextStep | null; tools: Tools };

const day = (iso?: string | null) => (iso ? new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", year: "numeric" }).format(new Date(iso + "T00:00:00")) : "");
const when = (iso: string) =>
  new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Kathmandu", weekday: "long", day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }).format(new Date(iso));
const today = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());

export default function VisaPage() {
  const [data, setData] = useState<Resp | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    studentApi<Resp>("/visa")
      .then(setData)
      .catch((e) => setError(e.message));
  }, []);

  if (!data) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;

  return (
    <div className="sd-page sv-page">
      <h1>My visa</h1>
      <p className="muted-text">Your appointments, anything the visa office has asked for, and the money you need to show. Your counsellor keeps this up to date.</p>

      {data.next && (
        <Link href={data.next.href} className={`sv-next${data.next.late ? " sv-next-late" : ""}`}>
          <span>Next step</span>
          <strong>{data.next.text}</strong>
        </Link>
      )}

      {data.applications.length === 0 && (
        <div className="account-card">
          <p className="muted-text">
            This page fills in when your application reaches the visa stage (after your CAS or CoE). Until then, see <Link href="/account/documents">My documents</Link>{" "}
            and the <Link href="/tools/funding-calculator">funding calculator</Link>.
          </p>
        </div>
      )}

      {data.applications.map((a) => {
        const upcoming = a.appointments.filter((x) => x.status === "booked" && Date.parse(x.startsAt) > Date.now() - 2 * 3600e3);
        const past = a.appointments.filter((x) => !upcoming.includes(x));
        const sum = a.funds ? fundsSummary(data.tools, a.funds) : null;
        const rate = sum ? (sum.currency === "GBP" ? data.tools.rates.gbp : data.tools.rates.aud) : 0;
        const win = a.funds?.scheme === "uk" && a.plannedLodgeOn ? ukStatementWindow(a.plannedLodgeOn, data.tools.uk.holdDays) : null;
        return (
          <section key={a.applicationId} className="account-card sv-app">
            <h2>{[a.university, a.country].filter(Boolean).join(", ")}</h2>
            <p className="muted-text">
              {a.stage}
              {a.lodgedOn && ` · applied on ${day(a.lodgedOn)}`}
            </p>

            {a.decision === "granted" && (
              <div className="sv-box sv-ok">
                <h3>Your visa is granted</h3>
                <dl className="sv-dl">
                  {a.validFrom && (
                    <>
                      <dt>Valid</dt>
                      <dd>
                        {day(a.validFrom)} to {day(a.validTo)}
                      </dd>
                    </>
                  )}
                  {a.enterBy && (
                    <>
                      <dt>Enter by</dt>
                      <dd>{day(a.enterBy)}</dd>
                    </>
                  )}
                  {a.conditions && (
                    <>
                      <dt>Conditions</dt>
                      <dd>{a.conditions}</dd>
                    </>
                  )}
                </dl>
                <p>Check that your name, dates and passport number are right, and tell us at once if anything is wrong.</p>
                <Link href="/account/departure" className="btn btn-primary btn-sm">
                  Next: get ready to fly
                </Link>
              </div>
            )}
            {a.decision === "refused" && (
              <div className="sv-box">
                <h3>About your visa decision</h3>
                <p>
                  The visa office has not granted this visa. Your counsellor will call you to go through the letter with you and talk about your options. Please keep
                  the letter safe and don&apos;t make any new application before you&apos;ve spoken.
                </p>
              </div>
            )}

            {a.requests.map((r) => (
              <div key={r.id} className={`sv-box sv-req${r.dueOn < today() ? " sv-late" : ""}`}>
                <h3>
                  <Icon name="bell" size={16} /> The visa office asked for more information
                </h3>
                <p>
                  <strong>Deadline: {day(r.dueOn)}</strong>
                </p>
                {r.text && <p>{r.text}</p>}
                {r.documents.length > 0 && <p>Documents: {r.documents.join(", ")}</p>}
                <Link href="/account/documents" className="btn btn-primary btn-sm">
                  Upload them
                </Link>
              </div>
            ))}

            {a.waiting && a.requests.length === 0 && (
              <p className="sv-wait">
                <Icon name="clock" size={16} /> Your application is with the visa office. Some take longer than others; we&apos;ll tell you as soon as there&apos;s news.
              </p>
            )}

            <h3 className="sv-h">Appointments</h3>
            {upcoming.length === 0 && <p className="muted-text">None booked yet. Your counsellor adds them here when they&apos;re booked.</p>}
            <ul className="sv-appts">
              {upcoming.map((x) => (
                <li key={x.id}>
                  <strong>{x.label}</strong>
                  <span className="sv-when">{when(x.startsAt)}</span>
                  {x.place && <span>{x.place}</span>}
                  {x.studentNote && <p>{x.studentNote}</p>}
                  {x.bring && (
                    <p>
                      <strong>Bring:</strong> {x.bring}
                    </p>
                  )}
                  <a href={`/api/student/visa/appointments/${x.id}/ics`} className="sv-cal" download>
                    <Icon name="download" size={14} /> Add to calendar
                  </a>
                </li>
              ))}
            </ul>
            {past.length > 0 && (
              <p className="muted-text sv-past">
                Earlier: {past.map((x) => `${x.label} (${new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short" }).format(new Date(x.startsAt))})`).join(", ")}
              </p>
            )}

            {sum && a.decision === "" && (
              <>
                <h3 className="sv-h">Money to show</h3>
                <div className="sv-box">
                  <p className="sv-amount">
                    {money(sum.currency, sum.total)}
                    {rate > 0 && <small> ≈ {npr(sum.total * rate)}</small>}
                  </p>
                  <ul>
                    {sum.lines.map(([l, n]) => (
                      <li key={l}>
                        {l}: {money(sum.currency, n)}
                      </li>
                    ))}
                  </ul>
                  {win && (
                    <p>
                      Keep at least this amount in the account <strong>every day for {data.tools.uk.holdDays} days in a row</strong>, ending no earlier than{" "}
                      {day(win.earliestEnd)} (the period must end within {ukStatementMaxAgeDays} days of applying). For example, from {day(win.from)} to{" "}
                      {day(win.to)}.
                    </p>
                  )}
                  {a.funds?.checked && (
                    <p className="sv-checked">
                      <Icon name="check" size={14} /> Your counsellor has checked your funds.
                    </p>
                  )}
                  <a href={sum.sourceUrl} target="_blank" rel="noopener noreferrer">
                    Official rules
                  </a>
                </div>
              </>
            )}

            {a.practice && (
              <p className="sv-practice">
                <Link href="/account/practice">Practise your visa interview</Link>: answer the kind of questions you may be asked and get feedback. Be honest and
                speak in your own words; don&apos;t learn answers by heart.
              </p>
            )}
          </section>
        );
      })}
      <p className="muted-text sd-foot">
        No one can promise a visa: the decision is the visa office&apos;s alone. What helps is honest, consistent information and complete documents.
      </p>
    </div>
  );
}
