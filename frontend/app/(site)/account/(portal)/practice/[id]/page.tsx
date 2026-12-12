"use client";

import Link from "next/link";
import { use, useEffect, useState } from "react";
import Icon from "@/components/Icon";
import { formatDay, scoreBand, studentApi, type InterviewKind, type PracticeSession } from "@/lib/student";

export default function PracticeResult({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const [s, setS] = useState<PracticeSession | null>(null);
  const [kinds, setKinds] = useState<InterviewKind[]>([]);
  const [error, setError] = useState("");
  const [retrying, setRetrying] = useState(false);

  useEffect(() => {
    studentApi<{ kinds: InterviewKind[] }>("/practice/options").then((d) => setKinds(d.kinds)).catch(() => {});
  }, []);

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    let stopped = false;
    const load = () =>
      studentApi<PracticeSession>(`/practice/${id}`)
        .then((d) => {
          if (stopped) return;
          setS(d);
          if (d.status === "scoring") timer = setTimeout(load, 3000);
        })
        .catch((e) => setError(e.message));
    load();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [id, retrying]);

  async function retry() {
    setError("");
    try {
      await studentApi(`/practice/${id}/finish`, { method: "POST", body: { answers: s?.answers ?? [] } });
      setRetrying((r) => !r);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't submit.");
    }
  }

  if (!s) return <p className="muted-text">{error || "Loading…"}</p>;
  const kind = kinds.find((k) => k.key === s.kind);
  const catLabel = (c: string) => kind?.categories.find((x) => x.key === c)?.label ?? c;

  if (s.status === "scoring" || s.status === "in_progress") {
    return (
      <div className="scoring-wait">
        <span className="spinner" />
        <h1>{s.status === "scoring" ? "Scoring your answers…" : "Not submitted yet"}</h1>
        <p className="muted-text">{s.status === "scoring" ? "This usually takes under a minute. You can leave this page and come back." : <Link href="/account/practice">Go back to finish this session.</Link>}</p>
      </div>
    );
  }
  if (s.status === "failed" || !s.result) {
    return (
      <div className="scoring-wait">
        <h1>We couldn&apos;t score this session</h1>
        <p className="muted-text">{s.error || "Something went wrong."} Your answers are saved.</p>
        {error && <p className="form-error">{error}</p>}
        <button className="btn btn-primary" onClick={retry}>
          Try scoring again
        </button>
      </div>
    );
  }

  const r = s.result;
  const band = scoreBand(r.overall);
  const answerText = Object.fromEntries(s.answers.map((a) => [a.questionId, a]));
  return (
    <div className="result">
      <Link className="link-btn" href="/account/practice">
        <Icon name="arrowLeft" size={16} /> All practice
      </Link>
      <div className="result-head">
        <div>
          <span className="eyebrow">
            {kind?.name ?? s.kind} · {formatDay(s.createdAt)}
          </span>
          <h1>Your feedback</h1>
          <p>{r.summary}</p>
        </div>
        <div className={`score-ring band-${band.tone}`}>
          <strong>{r.overall.toFixed(1)}</strong>
          <span>out of 10</span>
          <em>{band.label}</em>
        </div>
      </div>

      <div className="fix-first">
        <Icon name="zap" size={18} />
        <div>
          <strong>Fix this first</strong>
          <p>{r.fixFirst}</p>
        </div>
      </div>

      <div className="account-cards">
        <div className="account-card">
          <h2>What went well</h2>
          <ul className="tick-list">{r.strengths.map((x, i) => <li key={i}>{x}</li>)}</ul>
        </div>
        <div className="account-card">
          <h2>What to improve</h2>
          <ul className="arrow-list">{r.improvements.map((x, i) => <li key={i}>{x}</li>)}</ul>
        </div>
      </div>

      {Object.keys(r.categories).length > 1 && (
        <div className="cat-scores">
          {Object.entries(r.categories).map(([c, v]) => (
            <div key={c}>
              <span>{catLabel(c)}</span>
              <div className="progress-bar"><span style={{ width: `${v * 10}%` }} /></div>
              <strong>{v.toFixed(1)}</strong>
            </div>
          ))}
        </div>
      )}

      <h2 className="step-title">Question by question</h2>
      <ol className="answer-review">
        {s.questions.map((q) => {
          const a = r.answers.find((x) => x.questionId === q.id);
          const avg = a ? (a.content + a.communication + a.language) / 3 : 0;
          return (
            <li key={q.id}>
              <div className="answer-q">
                <h3>{q.question}</h3>
                <span className={`band band-${scoreBand(avg).tone}`}>{avg.toFixed(1)}</span>
              </div>
              <blockquote>{answerText[q.id]?.answer?.trim() || <em>No answer</em>}</blockquote>
              {a && (
                <>
                  <dl className="subscores">
                    <div><dt>Content</dt><dd>{a.content}/10</dd></div>
                    <div><dt>Communication</dt><dd>{a.communication}/10</dd></div>
                    <div><dt>Language</dt><dd>{a.language}/10</dd></div>
                  </dl>
                  <p>{a.feedback}</p>
                  {a.tip && <p className="answer-tip"><strong>Try:</strong> {a.tip}</p>}
                  {a.redFlags.length > 0 && (
                    <ul className="red-flags">{a.redFlags.map((f, i) => <li key={i}>{f}</li>)}</ul>
                  )}
                </>
              )}
            </li>
          );
        })}
      </ol>
      <p className="calc-sources">AI feedback is a practice aid, not a prediction of your interview result. For a mock interview with a counsellor, <Link href="/contact#enquiry">book a session</Link>.</p>
      <div className="form-actions">
        <Link className="btn btn-primary" href="/account/practice">Practise again</Link>
        <Link className="btn btn-light" href="/account/progress">See your progress</Link>
      </div>
    </div>
  );
}
