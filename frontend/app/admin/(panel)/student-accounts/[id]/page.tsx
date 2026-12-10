"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import SetPasswordDialog from "@/components/admin/SetPasswordDialog";
import StatusBadge from "@/components/admin/StatusBadge";
import Icon from "@/components/Icon";
import { adminApi, formatDate, formatDateTime, type InterviewKindInfo, type StudentAccountRow } from "@/lib/admin";
import type { PracticeSession } from "@/lib/student";
import { checklists } from "@/lib/checklists";

type Detail = {
  student: StudentAccountRow;
  sessions: PracticeSession[];
  enquiries: { id: number; course: string; country: string; visaType: string; status: string; createdAt: string }[];
  checklist: Record<string, string[]>;
  kinds: InterviewKindInfo[];
};
const levels: Record<string, string> = { foundation: "Foundation", diploma: "Diploma", bachelor: "Bachelor's", master: "Master's", phd: "PhD" };
const countries: Record<string, string> = { gb: "United Kingdom", us: "USA", au: "Australia", ca: "Canada", in: "India" };
const statusText: Record<string, string> = { in_progress: "Not submitted", scoring: "Scoring", failed: "Scoring failed" };

export default function StudentAccountPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [d, setD] = useState<Detail | null>(null);
  const [open, setOpen] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [settingPw, setSettingPw] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    adminApi<Detail>(`/student-accounts/${id}`).then(setD).catch((e) => setError(e.message));
  }, [id]);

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
          <button className="btn btn-light" onClick={() => setSettingPw(true)}>Set password</button>
          <button className="btn btn-light danger" onClick={() => setConfirm(true)}>Delete account</button>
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
