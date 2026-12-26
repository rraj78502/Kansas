"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import { useAccount } from "@/components/account/AccountProvider";
import { type Academics, completeness } from "@/lib/academics";
import { checklists } from "@/lib/checklists";
import { formatDay, scoreBand, studentApi, type InterviewKind, type PracticeSession } from "@/lib/student";
import { longDay, npr, type PublicQuote } from "@/lib/quotes";
import { countdown, daysBetween, nepalToday, shortDay } from "@/lib/departure";
import type { StudentDeparture } from "@/lib/departure-student";

type Enquiry = { id: number; source: string; country: string; course: string; visaType: string; message: string; status: string; createdAt: string };
type Plan = { service: string; country: string; studyLevel: string; course: string; university: string; intake: string | null; status: string };
type PlanApp = { service: string; country: string; university: string; course: string; intake: string | null; stage: string; updatedAt: string };
type Plans = { plans: Plan[]; applications: PlanApp[] };
const monthName = (ym: string | null) =>
  ym ? new Intl.DateTimeFormat("en-GB", { month: "short", year: "numeric", timeZone: "UTC" }).format(new Date(`${ym}-01T00:00:00Z`)) : "";

const statusLabel: Record<string, string> = {
  new: "Received",
  contacted: "We've contacted you",
  in_progress: "In progress",
  converted: "Enrolled",
  closed: "Closed",
};

export default function AccountHome() {
  const { student } = useAccount();
  const [enquiries, setEnquiries] = useState<Enquiry[] | null>(null);
  const [sessions, setSessions] = useState<PracticeSession[] | null>(null);
  const [kinds, setKinds] = useState<InterviewKind[]>([]);
  const [done, setDone] = useState<Record<string, string[]>>({});
  const [academics, setAcademics] = useState<Academics | null>(null);
  const [plans, setPlans] = useState<Plans | null>(null);
  const [quotes, setQuotes] = useState<PublicQuote[]>([]);
  const [departures, setDepartures] = useState<StudentDeparture[]>([]);
  const [docsNeeded, setDocsNeeded] = useState({ missing: 0, rejected: 0 });

  useEffect(() => {
    studentApi<{ items: Enquiry[] }>("/enquiries").then((d) => setEnquiries(d.items)).catch(() => setEnquiries([]));
    studentApi<{ items: PracticeSession[] }>("/practice").then((d) => setSessions(d.items)).catch(() => setSessions([]));
    studentApi<{ kinds: InterviewKind[] }>("/practice/options").then((d) => setKinds(d.kinds)).catch(() => {});
    studentApi<{ done: Record<string, string[]> }>("/checklist").then((d) => setDone(d.done)).catch(() => {});
    studentApi<{ academics: Academics }>("/academics").then((d) => setAcademics(d.academics)).catch(() => {});
    studentApi<Plans>("/plans").then(setPlans).catch(() => {});
    studentApi<{ items: PublicQuote[] }>("/quotes").then((d) => setQuotes(d.items)).catch(() => {});
    studentApi<{ items: StudentDeparture[] }>("/departures").then((d) => setDepartures(d.items)).catch(() => {});
    const now = ["documents", "applied", "offer", "deposit", "cas_coe", "visa_lodged", "visa_granted", "ready_to_fly", "departed"];
    studentApi<{ applications: { stageKey: string; items: { stage: string; required: boolean; status: string }[] }[] }>("/documents")
      .then((d) => {
        let missing = 0,
          rejected = 0;
        for (const a of d.applications)
          for (const i of a.items) {
            if (i.status === "rejected") rejected++;
            else if (i.status === "missing" && i.required && now.indexOf(i.stage) <= now.indexOf(a.stageKey)) missing++;
          }
        setDocsNeeded({ missing, rejected });
      })
      .catch(() => {});
  }, []);

  const scored = (sessions ?? []).filter((s) => s.status === "scored");
  const latest = scored[0];
  const kindName = (k: string) => kinds.find((x) => x.key === k)?.name ?? k;
  const profileGaps = !student?.destination || !student?.course;

  return (
    <div className="account-home">
      <h1>Namaste, {student?.name?.split(" ")[0] || "there"}</h1>
      {profileGaps && (
        <div className="alert alert-info">
          <Icon name="user" size={18} />
          <span>
            Add your destination and course in your <Link href="/account/profile">profile</Link> so interview feedback can check your answers against your plans.
          </span>
        </div>
      )}

      {academics && completeness(academics).done < completeness(academics).total && (
        <div className="alert alert-info">
          <Icon name="graduation" size={18} />
          <span>
            Add your SEE, +2, degree and English test results in your <Link href="/account/academics">academic record</Link> ({completeness(academics).done} of{" "}
            {completeness(academics).total} done) so our counsellors can shortlist universities you qualify for.
          </span>
        </div>
      )}

      {(docsNeeded.missing > 0 || docsNeeded.rejected > 0) && (
        <div className="alert alert-info sd-home">
          <Icon name="file" size={18} />
          <span>
            {docsNeeded.rejected > 0 && (
              <>
                <strong>
                  {docsNeeded.rejected} {docsNeeded.rejected === 1 ? "document needs" : "documents need"} a new copy.
                </strong>{" "}
              </>
            )}
            {docsNeeded.missing > 0 && (
              <>
                {docsNeeded.missing} {docsNeeded.missing === 1 ? "document is" : "documents are"} still needed for your application.{" "}
              </>
            )}
            <Link href="/account/documents">Upload them</Link>
          </span>
        </div>
      )}

      {departures
        .filter((d) => !d.flightDate || daysBetween(nepalToday(), d.flightDate) >= -30)
        .slice(0, 1)
        .map((d) => {
          const pct = d.requiredTotal ? Math.round((d.requiredDone * 100) / d.requiredTotal) : 0;
          const today = nepalToday();
          const next = d.tasks
            .filter((t) => !t.done && t.dueDate)
            .sort((a, b) => (a.dueDate! < b.dueDate! ? -1 : 1))
            .slice(0, 3);
          return (
            <div key={d.id} className="account-card dp-home">
              <h2>
                <Icon name="plane" size={18} /> Getting ready to fly
              </h2>
              <p className="dp-home-when">
                {d.flightDate ? (
                  <>
                    <strong>{[d.city, d.country].filter(Boolean).join(", ")}</strong> · flight {shortDay(d.flightDate)}, {countdown(d.flightDate)}
                  </>
                ) : (
                  <>
                    <strong>{d.university || d.country}</strong> · add your flight date to start the countdown
                  </>
                )}
              </p>
              <div className="mini-progress">
                <span>Ready</span>
                <div className="progress-bar">
                  <span style={{ width: `${pct}%` }} />
                </div>
                <small>{pct}%</small>
              </div>
              {next.length > 0 && (
                <ul className="dp-home-next">
                  {next.map((t) => (
                    <li key={t.key} className={t.dueDate! < today ? "dp-late" : undefined}>
                      {t.label} <small>by {shortDay(t.dueDate)}</small>
                    </li>
                  ))}
                </ul>
              )}
              <Link className="btn btn-primary" href="/account/departure">
                Open my checklist
              </Link>
            </div>
          );
        })}

      <div className="account-cards">
        <div className="account-card">
          <h2>
            <Icon name="mic" size={18} /> Interview practice
          </h2>
          {sessions === null ? (
            <p className="muted-text">Loading…</p>
          ) : latest ? (
            <>
              <p className="big-score">
                {latest.overall?.toFixed(1)}
                <small>/10</small> <span className={`band band-${scoreBand(latest.overall ?? 0).tone}`}>{scoreBand(latest.overall ?? 0).label}</span>
              </p>
              <p className="muted-text">
                Latest: {kindName(latest.kind)}, {formatDay(latest.createdAt)}. {scored.length} scored {scored.length === 1 ? "session" : "sessions"}.
              </p>
            </>
          ) : (
            <p className="muted-text">Practise answering real-style visa interview questions out loud and get feedback.</p>
          )}
          <Link className="btn btn-primary" href="/account/practice">
            {latest ? "Practise again" : "Start practising"}
          </Link>
        </div>

        <div className="account-card">
          <h2>
            <Icon name="check" size={18} /> Document checklist
          </h2>
          {checklists.map((c) => {
            const total = c.phases.reduce((n, p) => n + p.items.length, 0);
            const ticked = (done[c.key] ?? []).length;
            return (
              <div key={c.key} className="mini-progress">
                <span>{c.name.split(":")[0]}</span>
                <div className="progress-bar">
                  <span style={{ width: `${Math.min(100, (ticked / total) * 100)}%` }} />
                </div>
                <small>
                  {Math.min(ticked, total)}/{total}
                </small>
              </div>
            );
          })}
          <Link className="btn btn-light" href="/tools/document-checklist">
            Open checklist
          </Link>
        </div>
      </div>

      {plans && (plans.plans.length > 0 || plans.applications.length > 0) && (
        <div className="account-card">
          <h2>
            <Icon name="graduation" size={18} /> Your study plans
          </h2>
          <p className="muted-text">What your counsellor is working on with you. Ask them if anything here looks wrong.</p>
          <ul className="enquiry-list">
            {plans.applications.map((a, n) => (
              <li key={`a${n}`}>
                <div>
                  <strong>{[a.service, a.country, a.university || a.course].filter(Boolean).join(" · ")}</strong>
                  <span>
                    Application{a.intake && ` for ${monthName(a.intake)}`} · updated {formatDay(a.updatedAt)}
                  </span>
                </div>
                <span className="status-pill status-in_progress">{a.stage}</span>
              </li>
            ))}
            {plans.plans.map((p, n) => (
              <li key={`p${n}`}>
                <div>
                  <strong>{[p.service, p.country].filter(Boolean).join(" · ")}</strong>
                  <span>{[p.studyLevel, p.course, p.university, p.intake && `${monthName(p.intake)} intake`].filter(Boolean).join(" · ") || "Details to be discussed"}</span>
                </div>
                <span className="status-pill status-new">{p.status}</span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {quotes.length > 0 && (
        <div className="account-card">
          <h2>
            <Icon name="wallet" size={18} /> Your quotes
          </h2>
          <p className="muted-text">Cost estimates from your counsellor. Open one to see the details, compare options or reply.</p>
          <ul className="enquiry-list">
            {quotes.map((q) => (
              <li key={q.token}>
                <div>
                  <a href={`/q/${q.token}`}>
                    <strong>{q.title}</strong>
                  </a>
                  <span>
                    {q.totalNpr != null && `About ${npr(q.totalNpr)}`}
                    {q.validUntil && ` · valid until ${longDay(q.validUntil)}`}
                  </span>
                </div>
                <span className={`status-pill ${q.status === "accepted" ? "status-converted" : "status-new"}`}>
                  {q.status === "accepted" ? "You chose this" : q.status === "declined" ? "Not for you" : "Open"}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}

      <div className="account-card">
        <h2>
          <Icon name="inbox" size={18} /> Your enquiries
        </h2>
        {enquiries === null ? (
          <p className="muted-text">Loading…</p>
        ) : enquiries.length === 0 ? (
          <p className="muted-text">
            You haven&apos;t sent us an enquiry from {student?.email} yet. <Link href="/contact#enquiry">Book a free counselling session</Link>.
          </p>
        ) : (
          <ul className="enquiry-list">
            {enquiries.map((e) => (
              <li key={e.id}>
                <div>
                  <strong>{[e.course, e.visaType, e.country].filter(Boolean).join(" · ") || "General enquiry"}</strong>
                  <span>Sent {formatDay(e.createdAt)}</span>
                </div>
                <span className={`status-pill status-${e.status}`}>{statusLabel[e.status] ?? e.status}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
