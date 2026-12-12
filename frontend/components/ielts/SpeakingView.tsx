"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Icon from "@/components/Icon";
import { speak, stopSpeaking, useDictation } from "@/components/account/useSpeech";
import { type Feedback, formatClock, ieltsApi, type Limits, type SpeakingPart, wordCount } from "@/lib/ielts";
import { FeedbackCard, usePolling } from "./Feedback";

type Q = { index: number; heading: string; text: string; example: boolean; spoken: string };
type Answer = { transcript: string; seconds: number; audio?: string };

/** The questions in order, as the API numbers them (examples are spoken but not marked separately). */
function questionsOf(sp: SpeakingPart): Q[] {
  if (sp.cue) {
    const c = sp.cue;
    const text = `${c.topic}\nYou should say:\n${c.points.map((p) => `• ${p}`).join("\n")}\n${c.followUp}`;
    return [{ index: 0, heading: "Cue card", text, example: false, spoken: `${c.topic}. You should say: ${c.points.join(", ")}. ${c.followUp}` }];
  }
  const out: Q[] = [];
  for (const t of sp.topics ?? [])
    for (const q of t.questions) out.push({ index: out.length, heading: t.title, text: q, example: !!t.example, spoken: q });
  return out;
}

export default function SpeakingView({
  sectionId,
  part,
  speaking,
  feedback: initial,
  limits: initialLimits,
}: {
  sectionId: number;
  part: number;
  speaking: SpeakingPart;
  feedback: Feedback[];
  limits: Limits;
}) {
  const questions = questionsOf(speaking);
  const cue = !!speaking.cue;
  const [current, setCurrent] = useState(0);
  const [played, setPlayed] = useState<Set<number>>(new Set());
  const [speakingNow, setSpeakingNow] = useState(false);
  const [answers, setAnswers] = useState<Record<number, Answer>>({});
  const [recording, setRecording] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [prep, setPrep] = useState<number | null>(null);
  const [micError, setMicError] = useState("");
  const [feedback, setFeedback] = useState(initial);
  const [limits, setLimits] = useState(initialLimits);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const rec = useRef<MediaRecorder | null>(null);
  const chunks = useRef<Blob[]>([]);
  const started = useRef(0);
  const tick = useRef<ReturnType<typeof setInterval> | null>(null);
  const urls = useRef<string[]>([]);
  const q = questions[current];
  const maxSeconds = cue ? 120 : 60;

  const dictation = useDictation(
    useCallback(
      (text: string) => setAnswers((a) => ({ ...a, [current]: { ...(a[current] ?? { seconds: 0 }), transcript: text } })),
      [current],
    ),
  );

  const setList = useCallback((f: (l: Feedback[]) => Feedback[]) => setFeedback(f), []);
  usePolling(feedback, setList);

  useEffect(
    () => () => {
      stopSpeaking();
      if (tick.current) clearInterval(tick.current);
      rec.current?.stream.getTracks().forEach((t) => t.stop());
      urls.current.forEach((u) => URL.revokeObjectURL(u));
    },
    [],
  );

  // Part 2: one minute to prepare, counting down.
  useEffect(() => {
    if (prep === null || prep <= 0) return;
    const t = setTimeout(() => setPrep(prep - 1), 1000);
    return () => clearTimeout(t);
  }, [prep]);

  function play() {
    setSpeakingNow(true);
    const ok = speak(q.spoken, () => {
      setSpeakingNow(false);
      setPlayed((s) => new Set(s).add(current));
      if (cue && prep === null) setPrep(60);
    });
    if (!ok) {
      setSpeakingNow(false);
      setPlayed((s) => new Set(s).add(current));
    }
  }

  const stopRecording = useCallback(() => {
    if (tick.current) clearInterval(tick.current);
    dictation.stop();
    if (rec.current && rec.current.state !== "inactive") rec.current.stop();
    setRecording(false);
  }, [dictation]);

  useEffect(() => {
    if (recording && elapsed >= maxSeconds) stopRecording();
  }, [recording, elapsed, maxSeconds, stopRecording]);

  async function record() {
    setMicError("");
    stopSpeaking();
    const index = current;
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const r = new MediaRecorder(stream);
      chunks.current = [];
      r.ondataavailable = (e) => e.data.size && chunks.current.push(e.data);
      r.onstop = () => {
        stream.getTracks().forEach((t) => t.stop());
        const url = URL.createObjectURL(new Blob(chunks.current, { type: r.mimeType }));
        urls.current.push(url);
        const seconds = Math.round((Date.now() - started.current) / 1000);
        setAnswers((a) => ({ ...a, [index]: { transcript: a[index]?.transcript ?? "", seconds, audio: url } }));
      };
      rec.current = r;
      r.start();
    } catch {
      setMicError("We couldn't use your microphone. Allow it in your browser, or type what you would say below.");
    }
    started.current = Date.now();
    setElapsed(0);
    setPrep(null);
    tick.current = setInterval(() => setElapsed(Math.round((Date.now() - started.current) / 1000)), 500);
    setRecording(true);
    dictation.listen(answers[index]?.transcript ?? "");
  }

  function go(i: number) {
    if (recording) stopRecording();
    stopSpeaking();
    setSpeakingNow(false);
    setCurrent(i);
  }

  const answered = Object.entries(answers).filter(([, a]) => a.transcript.trim()).length;
  const words = Object.values(answers).reduce((n, a) => n + wordCount(a.transcript), 0);
  const scoring = feedback.some((f) => f.status === "scoring");

  async function submit() {
    setError("");
    if (words < 10) {
      setError("Answer the questions out loud first: we need at least a few sentences to assess.");
      return;
    }
    setBusy(true);
    try {
      const responses = Object.entries(answers)
        .filter(([, a]) => a.transcript.trim())
        .map(([i, a]) => ({ index: Number(i), transcript: a.transcript.trim(), seconds: a.seconds }));
      const d = await ieltsApi<{ feedback: Feedback; limits: Limits }>(`/sections/${sectionId}/feedback`, { method: "POST", body: { responses }, quiet: true });
      setFeedback((l) => [d.feedback, ...l]);
      setLimits(d.limits);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't send your answers.");
    } finally {
      setBusy(false);
    }
  }

  const a = answers[current];
  const canRecord = played.has(current) && !speakingNow;
  return (
    <div className="isp">
      <div className="isp-intro">
        <p>{speaking.instructions}</p>
        <p className="muted">
          Press <b>Play question</b> to hear the examiner, then <b>Record</b> and answer out loud. Your words are written down as you speak; fix any mistakes
          before asking for feedback. Recordings stay on your device.
        </p>
      </div>

      {!cue && (
        <ol className="isp-steps" aria-label="Questions">
          {questions.map((x) => (
            <li key={x.index}>
              <button
                className={`${x.index === current ? "on" : ""}${answers[x.index]?.transcript.trim() ? " done" : ""}`}
                onClick={() => go(x.index)}
                aria-current={x.index === current ? "step" : undefined}
                aria-label={`Question ${x.index + 1}${answers[x.index]?.transcript.trim() ? ", answered" : ""}`}
              >
                {x.index + 1}
              </button>
            </li>
          ))}
        </ol>
      )}

      <div className="isp-card">
        <p className="isp-heading">
          {q.heading}
          {q.example && <span className="ir-tag">Warm-up</span>}
        </p>
        {played.has(current) || cue ? (
          <div className={cue ? "isp-cue" : "isp-question"}>
            {q.text.split("\n").map((l, i) => (
              <p key={i}>{l}</p>
            ))}
          </div>
        ) : (
          <p className="isp-hidden muted">Listen to the question first. It will appear here after it has been read.</p>
        )}

        <div className="isp-controls">
          <button className="ielts-btn ielts-btn-light" onClick={play} disabled={speakingNow || recording}>
            <Icon name="volume" size={16} /> {speakingNow ? "Speaking…" : played.has(current) ? "Hear again" : "Play question"}
          </button>
          {!recording ? (
            <button className="ielts-btn isp-rec" onClick={record} disabled={!canRecord}>
              <Icon name="mic" size={16} /> {a?.transcript ? "Record again" : "Record"}
            </button>
          ) : (
            <button className="ielts-btn isp-rec on" onClick={stopRecording}>
              <Icon name="stop" size={16} /> Stop {formatClock(elapsed)} / {formatClock(maxSeconds)}
            </button>
          )}
          {cue && prep !== null && prep > 0 && !recording && (
            <span className="isp-prep" role="timer" aria-live="polite">
              <Icon name="clock" size={15} /> Preparation: {formatClock(prep)}
            </span>
          )}
          {cue && prep === 0 && !recording && <span className="isp-prep now">Time to speak: up to two minutes.</span>}
        </div>
        {cue && <p className="muted isp-tip">You have one minute to make notes, then speak for one to two minutes.</p>}
        {(micError || dictation.error) && <p className="ielts-error">{micError || dictation.error}</p>}
        {!dictation.supported && <p className="muted">Your browser can&apos;t write down speech. Record yourself, then type what you said.</p>}

        <label className="isp-label" htmlFor="isp-transcript">
          Your answer (as written down)
        </label>
        <textarea
          id="isp-transcript"
          value={a?.transcript ?? ""}
          onChange={(e) => setAnswers((x) => ({ ...x, [current]: { ...(x[current] ?? { seconds: 0 }), transcript: e.target.value } }))}
          placeholder={canRecord ? "Your words appear here as you speak." : ""}
          readOnly={recording}
          rows={cue ? 8 : 4}
          maxLength={6000}
        />
        {a?.audio && <audio controls src={a.audio} className="isp-audio" aria-label="Your recording" />}

        {!cue && (
          <div className="isp-nav">
            <button className="ielts-btn ielts-btn-light" onClick={() => go(current - 1)} disabled={current === 0}>
              <Icon name="arrowLeft" size={15} /> Previous
            </button>
            <button className="ielts-btn ielts-btn-light" onClick={() => go(current + 1)} disabled={current === questions.length - 1}>
              Next <Icon name="arrow" size={15} />
            </button>
          </div>
        )}
      </div>

      <div className="iw-bar">
        <span>
          {answered} of {questions.length} answered, {words} words
        </span>
        <span className="iw-limit muted">
          {limits.available ? `${limits.max - limits.used} of ${limits.max} feedbacks left per ${limits.window}` : "AI feedback is offline"}
        </span>
        <button className="ielts-btn" onClick={submit} disabled={busy || scoring || recording || !limits.available || limits.used >= limits.max}>
          <Icon name="sparkle" size={16} /> {busy ? "Sending…" : `Get feedback on Part ${part}`}
        </button>
      </div>
      {error && (
        <p className="ielts-error" role="alert">
          {error}
        </p>
      )}
      {feedback.length > 0 && (
        <div className="if-list">
          <h3>Your feedback</h3>
          {feedback.map((f, i) => (
            <FeedbackCard key={f.id} f={f} label={`Part ${part}`} open={i === 0} questions={questions.map((x) => x.text)} />
          ))}
        </div>
      )}
    </div>
  );
}
