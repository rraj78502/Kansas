"use client";

import { useEffect, useRef, useState } from "react";
import Icon from "@/components/Icon";
import { bandText, bandTone, type Criterion, type Feedback, ieltsApi, type SpeakingResult, type WritingResult } from "@/lib/ielts";

const dateFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** Polls feedback that is still being marked. */
export function usePolling(list: Feedback[], setList: (f: (l: Feedback[]) => Feedback[]) => void) {
  const pending = list.filter((f) => f.status === "scoring").map((f) => f.id).join(",");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    if (!pending) return;
    let stop = false;
    const tick = async () => {
      for (const id of pending.split(",")) {
        try {
          const d = await ieltsApi<{ feedback: Feedback }>(`/feedback/${id}`, { quiet: true });
          if (d.feedback.status !== "scoring") setList((l) => l.map((f) => (f.id === d.feedback.id ? d.feedback : f)));
        } catch {
          // try again on the next tick
        }
      }
      if (!stop) timer.current = setTimeout(tick, 3000);
    };
    timer.current = setTimeout(tick, 3000);
    return () => {
      stop = true;
      if (timer.current) clearTimeout(timer.current);
    };
  }, [pending, setList]);
}

function CriterionRow({ name, c }: { name: string; c: Criterion }) {
  return (
    <div className="if-crit">
      <div className="if-crit-head">
        <span>{name}</span>
        <b className={`band-${bandTone(c.band)}`}>{bandText(c.band)}</b>
      </div>
      <p>{c.comment}</p>
    </div>
  );
}

function Lists({ strengths, improvements }: { strengths: string[]; improvements: string[] }) {
  return (
    <div className="if-lists">
      {strengths.length > 0 && (
        <div>
          <h5>What went well</h5>
          <ul>
            {strengths.map((s, i) => (
              <li key={i}>{s}</li>
            ))}
          </ul>
        </div>
      )}
      {improvements.length > 0 && (
        <div>
          <h5>To improve</h5>
          <ul>
            {improvements.map((s, i) => (
              <li key={i}>{s}</li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function Corrections({ items }: { items: { original: string; better: string; why: string }[] }) {
  if (!items.length) return null;
  return (
    <div className="if-corrections">
      <h5>Corrections</h5>
      <ul>
        {items.map((c, i) => (
          <li key={i}>
            <del>{c.original}</del> <Icon name="arrow" size={13} /> <ins>{c.better}</ins>
            {c.why && <span className="muted"> ({c.why})</span>}
          </li>
        ))}
      </ul>
    </div>
  );
}

export function FeedbackCard({ f, label, questions, open: startOpen }: { f: Feedback; label: string; questions?: string[]; open?: boolean }) {
  const [open, setOpen] = useState(!!startOpen);
  if (f.status === "scoring")
    return (
      <div className="if-card if-wait" role="status">
        <span className="spinner" /> Marking your {f.kind === "writing" ? "writing" : "answers"}… this usually takes under a minute.
      </div>
    );
  if (f.status === "failed")
    return (
      <div className="if-card if-failed" role="alert">
        <Icon name="x" size={16} /> {f.error || "Marking failed. Please try again."}
      </div>
    );
  const r = f.result;
  return (
    <div className="if-card">
      <button className="if-summary" onClick={() => setOpen(!open)} aria-expanded={open}>
        <span>
          {label} band score <small className="muted">{dateFmt.format(new Date(f.createdAt))}</small>
        </span>
        <b className={`if-band band-${bandTone(f.band)}`}>{bandText(f.band)}</b>
        <Icon name="chevronDown" size={16} />
      </button>
      {open && r && "writing" in r && <WritingDetail r={r} />}
      {open && r && "speaking" in r && <SpeakingDetail r={r} questions={questions ?? []} />}
    </div>
  );
}

function WritingDetail({ r }: { r: WritingResult }) {
  const w = r.writing;
  return (
    <div className="if-body">
      <p>{w.summary}</p>
      <div className="if-crits">
        <CriterionRow name={r.task === 1 ? "Task Achievement" : "Task Response"} c={w.taskResponse} />
        <CriterionRow name="Coherence and Cohesion" c={w.coherence} />
        <CriterionRow name="Lexical Resource" c={w.lexical} />
        <CriterionRow name="Grammatical Range and Accuracy" c={w.grammar} />
      </div>
      <Lists strengths={w.strengths} improvements={w.improvements} />
      <Corrections items={w.corrections} />
      <p className="if-note">{r.words} words. AI marking is an estimate to guide practice, not an official IELTS score.</p>
    </div>
  );
}

function SpeakingDetail({ r, questions }: { r: SpeakingResult; questions: string[] }) {
  const s = r.speaking;
  return (
    <div className="if-body">
      <p>{s.summary}</p>
      <div className="if-crits">
        <CriterionRow name="Fluency and Coherence" c={s.fluency} />
        <CriterionRow name="Lexical Resource" c={s.lexical} />
        <CriterionRow name="Grammatical Range and Accuracy" c={s.grammar} />
        <div className="if-crit">
          <div className="if-crit-head">
            <span>Pronunciation</span>
            <b className="band-none">–</b>
          </div>
          <p>{s.pronunciation}</p>
        </div>
      </div>
      <Lists strengths={s.strengths} improvements={s.improvements} />
      <Corrections items={s.corrections} />
      {s.answers.length > 0 && (
        <div className="if-answers">
          <h5>Answer by answer</h5>
          <ol>
            {s.answers.map((a, i) => (
              <li key={i}>
                {questions[a.index] && <strong>{questions[a.index].split("\n")[0]}</strong>}
                <p>{a.comment}</p>
                {a.better && (
                  <p className="if-better">
                    <span className="ir-tag">Try</span> {a.better}
                  </p>
                )}
              </li>
            ))}
          </ol>
        </div>
      )}
      <p className="if-note">The band is the average of the three criteria above; pronunciation can&apos;t be judged from a transcript. AI marking is an estimate, not an official score.</p>
    </div>
  );
}
