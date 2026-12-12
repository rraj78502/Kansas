"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import PracticeRunner from "@/components/account/PracticeRunner";
import { formatDay, scoreBand, studentApi, StudentApiError, type InterviewKind, type PracticeSession } from "@/lib/student";
import { flagUrl } from "@/lib/site";

type Options = {
  kinds: InterviewKind[];
  available: boolean;
  dailyLimit: number;
  usedToday: number;
  fullQuestions: number;
  drillQuestions: number;
};

export default function PracticePage() {
  const [opts, setOpts] = useState<Options | null>(null);
  const [history, setHistory] = useState<PracticeSession[]>([]);
  const [kind, setKind] = useState("");
  const [category, setCategory] = useState("");
  const [session, setSession] = useState<PracticeSession | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    studentApi<Options>("/practice/options")
      .then((o) => {
        setOpts(o);
        setKind((k) => k || o.kinds[0]?.key || "");
      })
      .catch((e) => setError(e.message));
    studentApi<{ items: PracticeSession[] }>("/practice").then((d) => setHistory(d.items)).catch(() => {});
  }, []);

  async function start() {
    setBusy(true);
    setError("");
    try {
      setSession(await studentApi<PracticeSession>("/practice", { method: "POST", body: { kind, category } }));
    } catch (e) {
      setError(e instanceof StudentApiError ? e.message : "Couldn't start the session.");
    } finally {
      setBusy(false);
    }
  }

  async function resume(id: number) {
    try {
      setSession(await studentApi<PracticeSession>(`/practice/${id}`));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't open that session.");
    }
  }

  if (session && opts) return <PracticeRunner session={session} kinds={opts.kinds} onExit={() => setSession(null)} />;
  if (!opts) return <p className="muted-text">{error || "Loading…"}</p>;

  const selected = opts.kinds.find((k) => k.key === kind);
  const left = Math.max(0, opts.dailyLimit - opts.usedToday);
  const unfinished = history.filter((s) => s.status === "in_progress" || s.status === "failed");
  const done = history.filter((s) => s.status === "scored" || s.status === "scoring");
  const kindName = (k: string) => opts.kinds.find((x) => x.key === k)?.name ?? k;

  return (
    <div className="practice-setup">
      <h1>Interview practice</h1>
      <p className="lead-text">
        Answer each question out loud, as you would in the real interview. We turn your speech into text and give you a score and feedback on every answer.
      </p>
      {!opts.available && (
        <div className="alert alert-warn">
          Scoring is offline right now. You can still practise and save answers, then submit them for scoring later.
        </div>
      )}

      <h2 className="step-title">1. Choose your interview</h2>
      <div className="kind-grid" role="radiogroup" aria-label="Interview type">
        {opts.kinds.map((k) => (
          <button
            key={k.key}
            role="radio"
            aria-checked={kind === k.key}
            className={`kind-card${kind === k.key ? " active" : ""}`}
            onClick={() => {
              setKind(k.key);
              setCategory("");
            }}
          >
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={flagUrl(k.country)} alt="" width={28} height={20} />
            <strong>{k.name}</strong>
            <span>{k.about}</span>
          </button>
        ))}
      </div>

      {selected && (
        <>
          <h2 className="step-title">2. Full mock or one topic?</h2>
          <div className="filter-chips" role="radiogroup" aria-label="Topic">
            <button role="radio" aria-checked={category === ""} className={category === "" ? "active" : ""} onClick={() => setCategory("")}>
              Full mock interview · {opts.fullQuestions} questions
            </button>
            {selected.categories
              .filter((c) => c.count > 0)
              .map((c) => (
                <button key={c.key} role="radio" aria-checked={category === c.key} className={category === c.key ? "active" : ""} onClick={() => setCategory(c.key)}>
                  {c.label} · {Math.min(opts.drillQuestions, c.count)}
                </button>
              ))}
          </div>
        </>
      )}

      <div className="practice-start">
        <button className="btn btn-primary btn-lg" onClick={start} disabled={busy || !kind}>
          <Icon name="mic" size={18} /> {busy ? "Starting…" : "Start practice"}
        </button>
        <span className="muted-text">
          {left} of {opts.dailyLimit} scored {opts.dailyLimit === 1 ? "session" : "sessions"} left today. Works best in Chrome or Edge with a microphone; you can also type.
        </span>
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}

      {unfinished.length > 0 && (
        <>
          <h2 className="step-title">Not submitted yet</h2>
          <ul className="session-list">
            {unfinished.map((s) => (
              <li key={s.id}>
                <div>
                  <strong>{kindName(s.kind)}</strong>
                  <span>
                    {formatDay(s.createdAt)} · {s.answers.filter((a) => a.answer.trim()).length}/{s.questions.length} answered
                    {s.status === "failed" && " · scoring failed"}
                  </span>
                </div>
                <button className="btn btn-light" onClick={() => resume(s.id)}>
                  Continue
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {done.length > 0 && (
        <>
          <h2 className="step-title">Past sessions</h2>
          <ul className="session-list">
            {done.map((s) => (
              <li key={s.id}>
                <div>
                  <strong>{kindName(s.kind)}</strong>
                  <span>{formatDay(s.createdAt)}</span>
                </div>
                {s.overall != null ? (
                  <span className={`band band-${scoreBand(s.overall).tone}`}>{s.overall.toFixed(1)}/10</span>
                ) : (
                  <span className="band">Scoring…</span>
                )}
                <Link className="btn btn-light" href={`/account/practice/${s.id}`}>
                  View
                </Link>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
