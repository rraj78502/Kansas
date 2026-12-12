"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Icon from "@/components/Icon";
import { type Feedback, ieltsApi, type Limits, type WritingTask, wordCount } from "@/lib/ielts";
import Chart from "./Chart";
import { ProcessView } from "./Diagrams";
import { FeedbackCard, usePolling } from "./Feedback";

type Props = {
  sectionId: number;
  task: number;
  writing: WritingTask;
  imageUrl?: string;
  draft: string;
  feedback: Feedback[];
  limits: Limits;
};

export default function WritingView({ sectionId, task, writing, imageUrl, draft, feedback: initial, limits: initialLimits }: Props) {
  const [text, setText] = useState(draft);
  const [saved, setSaved] = useState<"saved" | "saving" | "unsaved" | "error">("saved");
  const [feedback, setFeedback] = useState(initial);
  const [limits, setLimits] = useState(initialLimits);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [showSample, setShowSample] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const latest = useRef(text);
  latest.current = text;

  const save = useCallback(async () => {
    setSaved("saving");
    try {
      await ieltsApi(`/sections/${sectionId}/draft`, { method: "PUT", body: { body: latest.current }, quiet: true });
      setSaved("saved");
    } catch {
      setSaved("error");
    }
  }, [sectionId]);

  useEffect(() => () => {
    if (timer.current) clearTimeout(timer.current);
  }, []);

  function change(v: string) {
    setText(v);
    setSaved("unsaved");
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(save, 1200);
  }

  const setList = useCallback((f: (l: Feedback[]) => Feedback[]) => setFeedback(f), []);
  usePolling(feedback, setList);

  const words = wordCount(text);
  const scoring = feedback.some((f) => f.status === "scoring");

  async function submit() {
    setError("");
    if (words < 30) {
      setError("Write at least 30 words before asking for feedback.");
      return;
    }
    setBusy(true);
    try {
      if (timer.current) clearTimeout(timer.current);
      const d = await ieltsApi<{ feedback: Feedback; limits: Limits }>(`/sections/${sectionId}/feedback`, { method: "POST", body: { text }, quiet: true });
      setFeedback((l) => [d.feedback, ...l]);
      setLimits(d.limits);
      setSaved("saved");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't send your writing.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="iw">
      <div className="iw-task">
        <div className="iw-prompt">
          <p className="iw-meta">
            <Icon name="clock" size={15} /> You should spend about {writing.minutes} minutes on this task.
          </p>
          {writing.prompt.split("\n").map((p, i) => (p.trim() ? <p key={i}>{p}</p> : null))}
          <p className="iw-instructions">{writing.instructions}</p>
          <p className="iw-meta">Write at least {writing.minWords} words.</p>
        </div>
        {writing.chart && <Chart chart={writing.chart} />}
        {writing.process && <ProcessView process={writing.process} />}
        {writing.imageFile && imageUrl && (
          // eslint-disable-next-line @next/next/no-img-element
          <img className="iw-image" src={imageUrl} alt={`Picture for Writing Task ${task}`} />
        )}
        {writing.sample && writing.sample.length > 0 && (
          <div className="iw-sample">
            <button className="ielts-btn ielts-btn-light" onClick={() => setShowSample(!showSample)} aria-expanded={showSample}>
              <Icon name="bulb" size={16} /> {showSample ? "Hide" : "Show"} model answer
            </button>
            {showSample && (
              <article>
                <h4>
                  {writing.sampleTitle || "Model answer"}
                  {writing.sampleBand ? <span className="ir-tag">Band {writing.sampleBand}</span> : null}
                </h4>
                {writing.sample.map((p, i) => (
                  <p key={i}>{p}</p>
                ))}
              </article>
            )}
          </div>
        )}
      </div>

      <div className="iw-editor">
        <label htmlFor="iw-text" className="sr-only">
          Your answer
        </label>
        <textarea
          id="iw-text"
          value={text}
          onChange={(e) => change(e.target.value)}
          onBlur={() => saved === "unsaved" && save()}
          placeholder="Start writing your answer here…"
          spellCheck={false}
          maxLength={20000}
        />
        <div className="iw-bar">
          <span className={`iw-count${words >= writing.minWords ? " ok" : ""}`}>
            {words} {words === 1 ? "word" : "words"}
            {words < writing.minWords && <span className="muted"> ({writing.minWords - words} to go)</span>}
          </span>
          <span className="iw-saved muted" aria-live="polite">
            {saved === "saving" ? "Saving…" : saved === "saved" ? "Saved" : saved === "error" ? "Not saved, check your connection" : ""}
          </span>
          <span className="iw-limit muted">
            {limits.available ? `${limits.max - limits.used} of ${limits.max} feedbacks left per ${limits.window}` : "AI feedback is offline"}
          </span>
          <button className="ielts-btn" onClick={submit} disabled={busy || scoring || !limits.available || limits.used >= limits.max}>
            <Icon name="sparkle" size={16} /> {busy ? "Sending…" : "Get feedback"}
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
              <FeedbackCard key={f.id} f={f} label={`Task ${task}`} open={i === 0} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
