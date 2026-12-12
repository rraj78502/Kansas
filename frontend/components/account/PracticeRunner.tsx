"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import Icon from "../Icon";
import { studentApi, StudentApiError, type InterviewKind, type PracticeAnswer, type PracticeSession } from "@/lib/student";
import { speak, stopSpeaking, useDictation } from "./useSpeech";

type Props = { session: PracticeSession; kinds: InterviewKind[]; onExit: () => void };

export default function PracticeRunner({ session, kinds, onExit }: Props) {
  const router = useRouter();
  const kind = kinds.find((k) => k.key === session.kind);
  const [answers, setAnswers] = useState<Record<number, PracticeAnswer>>(() =>
    Object.fromEntries(session.answers.map((a) => [a.questionId, a])),
  );
  const firstOpen = session.questions.findIndex((q) => !answers[q.id]?.answer?.trim());
  const [index, setIndex] = useState(firstOpen < 0 ? session.questions.length - 1 : firstOpen);
  const [readAloud, setReadAloud] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const startedAt = useRef<number | null>(null);
  const dirty = useRef(false);

  const q = session.questions[index];
  const current = answers[q.id]?.answer ?? "";
  const last = index === session.questions.length - 1;

  const setAnswer = useCallback(
    (text: string) => {
      dirty.current = true;
      setAnswers((a) => ({ ...a, [q.id]: { questionId: q.id, answer: text, seconds: a[q.id]?.seconds ?? 0 } }));
    },
    [q.id],
  );
  const dictation = useDictation(setAnswer);

  // Read each question aloud when it appears.
  useEffect(() => {
    if (readAloud) speak(q.question);
    return () => stopSpeaking();
  }, [q.id, q.question, readAloud]);

  const list = useCallback(
    (a: Record<number, PracticeAnswer>) => session.questions.map((x) => a[x.id]).filter(Boolean) as PracticeAnswer[],
    [session.questions],
  );

  function stopTimer() {
    if (startedAt.current) {
      const secs = Math.round((Date.now() - startedAt.current) / 1000);
      startedAt.current = null;
      setAnswers((a) => ({ ...a, [q.id]: { questionId: q.id, answer: a[q.id]?.answer ?? "", seconds: (a[q.id]?.seconds ?? 0) + secs } }));
    }
  }

  function toggleMic() {
    if (dictation.listening) {
      dictation.stop();
      stopTimer();
    } else {
      stopSpeaking();
      startedAt.current = Date.now();
      dictation.listen(current);
    }
  }

  async function save(a = answers) {
    if (!dirty.current) return;
    try {
      await studentApi(`/practice/${session.id}/answers`, { method: "PUT", body: { answers: list(a) } });
      dirty.current = false;
    } catch {
      /* kept in memory; saved again on the next step */
    }
  }

  async function go(to: number) {
    dictation.stop();
    stopTimer();
    setError("");
    await save();
    setIndex(to);
  }

  async function finish() {
    dictation.stop();
    stopTimer();
    setSaving(true);
    setError("");
    try {
      await studentApi(`/practice/${session.id}/finish`, { method: "POST", body: { answers: list(answers) } });
      router.push(`/account/practice/${session.id}`);
    } catch (e) {
      setError(e instanceof StudentApiError ? e.message : "Couldn't submit your answers.");
      setSaving(false);
    }
  }

  const answeredCount = session.questions.filter((x) => answers[x.id]?.answer?.trim()).length;
  const words = current.trim() ? current.trim().split(/\s+/).length : 0;

  return (
    <div className="runner">
      <div className="runner-top">
        <button className="link-btn" onClick={async () => { dictation.stop(); await save(); onExit(); }}>
          <Icon name="arrowLeft" size={16} /> Save and exit
        </button>
        <span>{kind?.name}</span>
        <label className="check-inline">
          <input type="checkbox" checked={readAloud} onChange={(e) => { setReadAloud(e.target.checked); if (!e.target.checked) stopSpeaking(); }} /> Read questions aloud
        </label>
      </div>
      <div className="runner-steps" aria-label={`Question ${index + 1} of ${session.questions.length}`}>
        {session.questions.map((x, i) => (
          <button
            key={x.id}
            className={`${i === index ? "current" : ""} ${answers[x.id]?.answer?.trim() ? "answered" : ""}`}
            onClick={() => go(i)}
            aria-label={`Question ${i + 1}`}
          >
            {i + 1}
          </button>
        ))}
      </div>

      <div className="runner-card">
        <span className="runner-cat">{kind?.categories.find((c) => c.key === q.category)?.label}</span>
        <h1>{q.question}</h1>
        <button className="link-btn" onClick={() => speak(q.question)}>
          <Icon name="volume" size={16} /> Hear it again
        </button>

        <div className="runner-answer">
          {dictation.supported && (
            <button className={`mic-btn${dictation.listening ? " live" : ""}`} onClick={toggleMic} aria-pressed={dictation.listening}>
              <Icon name={dictation.listening ? "stop" : "mic"} size={22} />
              {dictation.listening ? "Stop" : current ? "Continue speaking" : "Start speaking"}
            </button>
          )}
          <textarea
            value={current}
            onChange={(e) => setAnswer(e.target.value)}
            onFocus={() => { if (!startedAt.current && !dictation.listening) startedAt.current = Date.now(); }}
            onBlur={() => { if (!dictation.listening) stopTimer(); }}
            rows={7}
            maxLength={3000}
            placeholder={dictation.supported ? "Your spoken answer appears here. You can also type or correct it." : "Type your answer here. (Speaking needs Chrome or Edge.)"}
            aria-label="Your answer"
          />
          <div className="runner-meta">
            <span>{words} words</span>
            {dictation.listening && <span className="live-dot">Listening…</span>}
          </div>
          {dictation.error && <p className="form-error">{dictation.error}</p>}
        </div>
        <p className="runner-tip">Tip: aim for 30–90 seconds. Be specific, honest and consistent with your documents.</p>
      </div>

      {error && <p className="form-error" role="alert">{error}</p>}
      <div className="runner-nav">
        <button className="btn btn-light" onClick={() => go(index - 1)} disabled={index === 0}>
          Previous
        </button>
        {last ? (
          <button className="btn btn-primary" onClick={finish} disabled={saving || answeredCount === 0}>
            {saving ? "Submitting…" : `Submit ${answeredCount}/${session.questions.length} answers for feedback`}
          </button>
        ) : (
          <button className="btn btn-primary" onClick={() => go(index + 1)}>
            Next question
          </button>
        )}
      </div>
    </div>
  );
}
