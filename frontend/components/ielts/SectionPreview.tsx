"use client";

import "@/app/ielts/ielts.css";
import { useState } from "react";
import { type Section, type Skill } from "@/lib/ielts";
import { Audioscript } from "./AudioPlayer";
import Chart from "./Chart";
import Passage from "./Passage";
import Questions from "./Questions";

/** Read-only view of a section for the admin editor, with answers filled in. */
export default function SectionPreview({ skill, data, mediaBase }: { skill: Skill; data: Section; mediaBase: string }) {
  const [showAnswers, setShowAnswers] = useState(true);
  const answers: Record<string, string> = {};
  if (showAnswers) for (const [n, a] of Object.entries(data.answers ?? {})) answers[n] = a[0] ?? "";
  const groupImage = (i: number) => {
    const f = data.groups?.[i]?.imageFile;
    return f ? `${mediaBase}${f}` : "";
  };
  return (
    <div className="ielts ielts-embedded" data-theme="light">
      {(skill === "reading" || skill === "listening") && (
        <label className="ielts-preview-toggle">
          <input type="checkbox" checked={showAnswers} onChange={(e) => setShowAnswers(e.target.checked)} /> Fill in answers and show the guide
        </label>
      )}
      <h2>{data.title || "Untitled"}</h2>
      {data.intro && <p className="ip-intro">{data.intro}</p>}
      {skill === "reading" && (
        <Passage
          paragraphs={data.paragraphs ?? []}
          guide={data.guide}
          guided={showAnswers}
          notes={[]}
          noteMode={false}
          dictionary={false}
          onNotesChange={() => {}}
          onLookup={() => {}}
        />
      )}
      {skill === "listening" && (
        <>
          {data.audioFile && <audio controls src={`${mediaBase}${data.audioFile}`} />}
          <Audioscript script={data.script ?? []} current={-1} guide={data.guide} guided={showAnswers} onPick={() => {}} />
        </>
      )}
      {data.groups && data.groups.length > 0 && <Questions groups={data.groups} answers={answers} onAnswer={() => {}} imageUrl={groupImage} readOnly />}
      {skill === "reading" && (data.vocab?.length ?? 0) > 0 && (
        <>
          <h3>Vocabulary</h3>
          <ul>
            {data.vocab!.map((v) => (
              <li key={v.word}>
                <strong>{v.word}</strong>: {v.definition}
              </li>
            ))}
          </ul>
        </>
      )}
      {skill === "writing" && data.writing && (
        <>
          <div className="iw-prompt">
            {data.writing.prompt.split("\n").map((p, i) => (p.trim() ? <p key={i}>{p}</p> : null))}
            <p className="iw-instructions">{data.writing.instructions}</p>
            <p className="iw-meta">
              At least {data.writing.minWords} words, about {data.writing.minutes} minutes.
            </p>
          </div>
          {data.writing.chart && <Chart chart={data.writing.chart} />}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          {data.writing.imageFile && <img className="iw-image" src={`${mediaBase}${data.writing.imageFile}`} alt="Task picture" />}
          {data.writing.sample && data.writing.sample.length > 0 && (
            <div className="iw-sample">
              <h4>
                {data.writing.sampleTitle || "Model answer"} {data.writing.sampleBand ? `(band ${data.writing.sampleBand})` : ""}
              </h4>
              {data.writing.sample.map((p, i) => (
                <p key={i}>{p}</p>
              ))}
            </div>
          )}
        </>
      )}
      {skill === "speaking" && data.speaking && (
        <>
          <p>{data.speaking.instructions}</p>
          {data.speaking.cue && (
            <div className="isp-cue">
              <p>{data.speaking.cue.topic}</p>
              <p>You should say:</p>
              <ul>
                {data.speaking.cue.points.map((p) => (
                  <li key={p}>{p}</li>
                ))}
              </ul>
              <p>{data.speaking.cue.followUp}</p>
            </div>
          )}
          {data.speaking.topics?.map((t) => (
            <div key={t.title}>
              <h4>
                {t.title} {t.example && <span className="ir-tag">Warm-up</span>}
              </h4>
              <ol>
                {t.questions.map((q) => (
                  <li key={q}>{q}</li>
                ))}
              </ol>
            </div>
          ))}
        </>
      )}
    </div>
  );
}
