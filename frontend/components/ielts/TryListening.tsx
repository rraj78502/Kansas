"use client";

import Link from "next/link";
import { useRef, useState } from "react";
import Icon from "@/components/Icon";
import { ieltsPublic, type ListeningTry } from "@/lib/ielts";
import AudioPlayer, { type PlayerHandle } from "./AudioPlayer";

export default function TryListening({ data }: { data: ListeningTry }) {
  const [answer, setAnswer] = useState("");
  const [result, setResult] = useState<{ correct: boolean; answers: string[] } | null>(null);
  const [error, setError] = useState("");
  const ref = useRef<PlayerHandle>(null);
  async function check(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    try {
      setResult(await ieltsPublic<{ correct: boolean; answers: string[] }>("/check", { method: "POST", body: { sectionId: data.sectionId, n: data.n, answer } }));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't check that.");
    }
  }
  return (
    <div className="ih-try">
      <AudioPlayer ref={ref} src={data.hasAudio ? `/api/ielts/media/${data.sectionId}/audio` : undefined} script={data.lines} onLine={() => {}} />
      <form onSubmit={check} className="ih-try-q">
        <p>
          {data.before}{" "}
          <span className={`iq-blank ${result ? (result.correct ? "correct" : "wrong") : ""}`}>
            <span className="iq-num" aria-hidden="true">
              {data.n}
            </span>
            <input
              value={answer}
              onChange={(e) => {
                setAnswer(e.target.value);
                setResult(null);
              }}
              aria-label={`Question ${data.n}`}
              autoComplete="off"
              maxLength={100}
            />
          </span>{" "}
          {data.after}
        </p>
        <button className="ielts-btn ielts-btn-small" disabled={!answer.trim()}>
          Check
        </button>
      </form>
      {result && (
        <p className={result.correct ? "ih-ok" : "ih-no"} role="status">
          {result.correct ? (
            <>
              <Icon name="check" size={16} /> Correct!
            </>
          ) : (
            <>Not quite. The answer is {result.answers.join(" / ")}.</>
          )}
        </p>
      )}
      {error && <p className="ielts-error">{error}</p>}
      <p className="muted ih-from">
        From <Link href={data.source}>{data.name}</Link>
      </p>
    </div>
  );
}
