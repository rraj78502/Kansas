"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import SetPasswordDialog from "@/components/admin/SetPasswordDialog";
import StatusBadge from "@/components/admin/StatusBadge";
import Icon from "@/components/Icon";
import { useAdmin } from "@/components/admin/AdminShell";
import { adminApi, can, formatDate, formatDateTime, type InterviewKindInfo, type StudentAccountRow } from "@/lib/admin";
import type { PracticeSession } from "@/lib/student";
import { checklists } from "@/lib/checklists";
import { type Academics, boardName, courseFinderProfile, gradeText, levels as acadLevels, statusLabels, testExpiry, testName } from "@/lib/academics";

type Detail = {
  student: StudentAccountRow;
  sessions: PracticeSession[];
  enquiries: { id: number; course: string; country: string; visaType: string; status: string; createdAt: string }[];
  checklist: Record<string, string[]>;
  kinds: InterviewKindInfo[];
  academics: Academics;
  impersonations: { adminEmail: string; ip: string; startedAt: string }[];
};
const levels: Record<string, string> = { foundation: "Foundation", diploma: "Diploma", bachelor: "Bachelor's", master: "Master's", phd: "PhD" };
const countries: Record<string, string> = { gb: "United Kingdom", us: "USA", au: "Australia", ca: "Canada", in: "India" };
const statusText: Record<string, string> = { in_progress: "Not submitted", scoring: "Scoring", failed: "Scoring failed" };

export default function StudentAccountPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { user: me } = useAdmin();
  const [d, setD] = useState<Detail | null>(null);
  const [open, setOpen] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [settingPw, setSettingPw] = useState(false);
  const [impersonating, setImpersonating] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    adminApi<Detail>(`/student-accounts/${id}`).then(setD).catch((e) => setError(e.message));
  }, [id]);

  async function signInAs() {
    setBusy(true);
    try {
      await adminApi(`/student-accounts/${id}/impersonate`, { method: "POST", body: {} });
      window.location.assign("/account");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't sign in as this student.");
      setBusy(false);
      setImpersonating(false);
    }
  }

  async function remove() {
    setBusy(true);
    try {
      await adminApi(`/student-accounts/${id}`, { method: "DELETE" });
      router.push("/admin/student-accounts");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete.");
      setBusy(false);
      setConfirm(false);
    }
  }

  const back = <Link href="/admin/student-accounts" className="back-link"><Icon name="arrowLeft" size={16} /> All students</Link>;
  if (!d) return <>{back}{error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>}</>;
  const s = d.student;
  const kindName = (k: string) => d.kinds.find((x) => x.key === k)?.name ?? k;
  const catLabel = (k: string, c: string) => d.kinds.find((x) => x.key === k)?.categories.find((x) => x.key === c)?.label ?? c;

  return (
    <>
      {back}
      <div className="admin-head">
        <div>
          <h1>{s.name || s.email}</h1>
          <p>{s.email}{s.phone && <> · <a href={`tel:${s.phone}`}>{s.phone}</a></>} · {s.hasGoogle ? "signs in with Google" : "signs in with email"}{!s.emailVerified && " (email not confirmed)"} · joined {formatDate(s.createdAt)}{s.lastLoginAt && ` · last signed in ${formatDateTime(s.lastLoginAt)}`}</p>
        </div>
        <div className="row-actions">
          {can(me, "students.impersonate") && <button className="btn btn-primary" onClick={() => setImpersonating(true)}><Icon name="key" size={16} /> Sign in as student</button>}
          {can(me, "students.manage") && <button className="btn btn-light" onClick={() => setSettingPw(true)}>Set password</button>}
          {can(me, "students.manage") && <button className="btn btn-light danger" onClick={() => setConfirm(true)}>Delete account</button>}
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="editor-grid">
        <section className="panel">
          <h2>Plans</h2>
          <dl className="detail-list">
            <div><dt>Destination</dt><dd>{countries[s.destination] ?? "Not given"}</dd></div>
            <div><dt>Level</dt><dd>{levels[s.studyLevel] ?? "Not given"}</dd></div>
            <div><dt>Course</dt><dd>{s.course || "Not given"}</dd></div>
            <div><dt>University</dt><dd>{s.university || "Not given"}</dd></div>
            <div><dt>Intake</dt><dd>{s.intake || "Not given"}</dd></div>
          </dl>
        </section>
        <section className="panel">
          <h2>Document checklist</h2>
          {checklists.map((c) => {
            const total = c.phases.reduce((n, p) => n + p.items.length, 0);
            const done = new Set(d.checklist[c.key] ?? []);
            const missing = c.phases.flatMap((p) => p.items).filter((i) => !done.has(i.id));
            return (
              <div key={c.key} className="checklist-summary">
                <strong>{c.name.split(":")[0]}: {total - missing.length}/{total}</strong>
                {done.size > 0 && missing.length > 0 && <span className="sub">Still to do: {missing.slice(0, 4).map((i) => i.label).join("; ")}{missing.length > 4 ? "…" : ""}</span>}
              </div>
            );
          })}
        </section>
      </div>

      <AcademicsPanel a={d.academics} onCheck={() => {
        try {
          sessionStorage.setItem("kansas-course-student", JSON.stringify(courseFinderProfile(d.academics)));
        } catch {
          // storage blocked: the course finder just opens without the student's grades
        }
        router.push("/admin/courses");
      }} />

      <section className="panel">
        <h2>Enquiries from this email</h2>
        {d.enquiries.length === 0 ? <p className="muted">None.</p> : (
          <ul className="plain-list">
            {d.enquiries.map((e) => (
              <li key={e.id}>
                <Link href={`/admin/enquiries/${e.id}`}>{[e.course, e.visaType, e.country].filter(Boolean).join(" · ") || "General enquiry"}</Link>
                <span className="muted"> {formatDate(e.createdAt)}</span> <StatusBadge status={e.status} />
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="panel">
        <h2>Interview practice</h2>
        {d.sessions.length === 0 ? <p className="muted">No practice sessions yet.</p> : (
          <ul className="session-admin">
            {d.sessions.map((p) => (
              <li key={p.id}>
                <button className="session-row" onClick={() => setOpen(open === p.id ? null : p.id)} aria-expanded={open === p.id}>
                  <span><strong>{kindName(p.kind)}</strong>{p.category && ` · ${catLabel(p.kind, p.category)}`}</span>
                  <span className="muted">{formatDateTime(p.createdAt)}</span>
                  <span>{p.overall != null ? <strong>{p.overall.toFixed(1)}/10</strong> : <span className="muted">{statusText[p.status] ?? p.status}</span>}</span>
                </button>
                {open === p.id && (
                  <div className="session-body">
                    {p.result && <p><strong>Summary:</strong> {p.result.summary}</p>}
                    {p.result && <p><strong>Fix first:</strong> {p.result.fixFirst}</p>}
                    <ol>
                      {p.questions.map((q) => {
                        const a = p.answers.find((x) => x.questionId === q.id);
                        const sc = p.result?.answers.find((x) => x.questionId === q.id);
                        return (
                          <li key={q.id}>
                            <strong>{q.question}</strong>
                            <blockquote>{a?.answer?.trim() || <em>No answer</em>}</blockquote>
                            {sc && <p className="muted">Content {sc.content} · Communication {sc.communication} · Language {sc.language}. {sc.feedback}{sc.redFlags.length > 0 && ` Red flags: ${sc.redFlags.join("; ")}`}</p>}
                          </li>
                        );
                      })}
                    </ol>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
      {settingPw && (
        <SetPasswordDialog
          path={`/student-accounts/${id}/password`}
          name={s.name}
          email={s.email}
          note={s.hasGoogle ? "They can keep using Google too; this adds email sign-in." : !s.emailVerified ? "This also confirms their email address." : undefined}
          onClose={() => {
            setSettingPw(false);
            adminApi<Detail>(`/student-accounts/${id}`).then(setD).catch(() => {});
          }}
        />
      )}
      {impersonating && (
        <ConfirmDialog
          title={`Sign in as ${s.name || s.email}?`}
          message="You'll see the student portal exactly as they do, for up to an hour, on this browser. Anything you change is saved to their account. Their own sign-in isn't affected, and this is recorded on their page."
          confirmLabel="Sign in as student"
          busyLabel="Signing in…"
          tone="primary"
          busy={busy}
          onConfirm={signInAs}
          onCancel={() => setImpersonating(false)}
        />
      )}
      {d.impersonations.length > 0 && (
        <section className="panel">
          <h2>Staff sign-ins as this student</h2>
          <ul className="plain-list">
            {d.impersonations.map((x, k) => (
              <li key={k}>
                {x.adminEmail} <span className="muted">· {formatDateTime(x.startedAt)}{x.ip && ` · ${x.ip}`}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {confirm && (
        <ConfirmDialog
          title="Delete this student account?"
          message="This deletes their profile, practice sessions, AI chats and checklist. Their enquiries stay in Enquiries."
          busy={busy}
          onConfirm={remove}
          onCancel={() => setConfirm(false)}
        />
      )}
    </>
  );
}

function AcademicsPanel({ a, onCheck }: { a: Academics; onCheck: () => void }) {
  const filled = acadLevels.filter((l) => a[l.key]);
  const empty = filled.length === 0 && a.englishTests.length === 0 && !a.gaps;
  return (
    <section className="panel">
      <div className="panel-head-row">
        <h2>Academic record</h2>
        {!empty && (
          <button className="btn btn-light" onClick={onCheck}>
            <Icon name="graduation" size={16} /> Check against universities
          </button>
        )}
      </div>
      {empty ? (
        <p className="muted">The student hasn&apos;t added their academic record yet.</p>
      ) : (
        <>
          {a.updatedAt && <p className="muted small">Last updated {formatDateTime(a.updatedAt)}</p>}
          {filled.length > 0 && (
            <div className="table-wrap">
              <table className="table acad-table">
                <thead>
                  <tr>
                    <th>Level</th>
                    <th>Board or university</th>
                    <th>Programme and college</th>
                    <th>Years</th>
                    <th>Result</th>
                    <th>English grade</th>
                  </tr>
                </thead>
                <tbody>
                  {filled.map((l) => {
                    const q = a[l.key]!;
                    return (
                      <tr key={l.key}>
                        <td>
                          <strong>{l.short}</strong>
                          <span className="sub">{statusLabels[q.status as keyof typeof statusLabels]}</span>
                        </td>
                        <td>{boardName(l.key, q.board) || "Not given"}</td>
                        <td>
                          {q.programme || (l.key === "see" ? "" : "Not given")}
                          {q.institution && <span className="sub">{q.institution}</span>}
                        </td>
                        <td>
                          {[q.startYear, q.endYear].filter(Boolean).join("–") || "Not given"}
                          {q.years != null && <span className="sub">{q.years}-year course</span>}
                        </td>
                        <td>
                          {gradeText(q) || "Not given"}
                          {q.backlogs != null && q.backlogs > 0 && <span className="sub">{q.backlogs} back paper{q.backlogs === 1 ? "" : "s"}</span>}
                        </td>
                        <td>{q.englishGrade || (l.englishGrade ? "Not given" : "")}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          {filled.some((l) => a[l.key]!.notes) && (
            <dl className="detail-list acad-notes">
              {filled.filter((l) => a[l.key]!.notes).map((l) => (
                <div key={l.key}><dt>{l.short} notes</dt><dd>{a[l.key]!.notes}</dd></div>
              ))}
            </dl>
          )}
          <h3 className="acad-sub">English tests</h3>
          {a.englishTests.length === 0 ? <p className="muted">None added.</p> : (
            <ul className="plain-list">
              {a.englishTests.map((t, i) => {
                const exp = testExpiry(t);
                const bands = (["listening", "reading", "writing", "speaking"] as const).filter((k) => t[k] != null).map((k) => `${k[0].toUpperCase()} ${t[k]}`);
                return (
                  <li key={i}>
                    <strong>{testName(t)}</strong>{" "}
                    {t.status === "booked" ? <>booked{t.date && ` for ${formatDate(t.date)}`}</> : (
                      <>
                        overall <strong>{t.overall}</strong>{bands.length > 0 && ` (${bands.join(", ")})`}
                        {t.date && <span className="muted"> · taken {formatDate(t.date)}</span>}
                        {exp?.expired && <span className="acad-expired"> · expired</span>}
                      </>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
          <h3 className="acad-sub">Gaps and work experience</h3>
          <p className={a.gaps ? "acad-gaps" : "muted"}>{a.gaps || "Nothing added."}</p>
        </>
      )}
    </section>
  );
}
