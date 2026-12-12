"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import { bandText, bandTone, type BookKind, ieltsApi, kindLabel, partWord, type ScorePage, sectionPath, type Skill, skillLabel, skills, urlKind } from "@/lib/ielts";

export default function ScoreView({ kind, book, test }: { kind: BookKind; book: number; test: number }) {
  const params = useSearchParams();
  const [data, setData] = useState<ScorePage | null>(null);
  const [error, setError] = useState("");
  const [tab, setTab] = useState<Skill>((params.get("skill") as Skill) || "listening");
  const [reveal, setReveal] = useState(false);

  useEffect(() => {
    ieltsApi<ScorePage>(`/score/${urlKind(kind)}/${book}/${test}`)
      .then((d) => {
        setData(d);
        if (!params.get("skill")) {
          const first = (["listening", "reading"] as Skill[]).find((s) => d.scores[s]?.parts.length);
          if (first) setTab(first);
        }
      })
      .catch((e) => setError(e instanceof Error ? e.message : "Couldn't load your results."));
  }, [kind, book, test, params]);

  if (error)
    return (
      <div className="ielts-page">
        <p className="ielts-error">{error}</p>
      </div>
    );
  if (!data)
    return (
      <div className="ielts-loading" aria-busy="true">
        <span className="spinner" /> Marking…
      </div>
    );

  const s = data.scores;
  const objective = tab === "listening" || tab === "reading";
  const sc = s[tab];
  return (
    <div className="ielts-page is">
      <p className="is-crumb">
        <Link href={kind === "general" ? "/ielts/practice/general-training" : "/ielts/practice"}>{kindLabel(kind)} tests</Link> /{" "}
        {data.test.bookTitle || `${kindLabel(kind)} ${book}`} / Test {test}
      </p>
      <h1>Your results</h1>

      <div className="is-cards">
        {skills.map((sk) => {
          const x = s[sk];
          const has = x && x.parts.length > 0;
          return (
            <button key={sk} className={`is-card${tab === sk ? " on" : ""}`} onClick={() => setTab(sk)} disabled={!has} aria-pressed={tab === sk}>
              <span>{skillLabel[sk]}</span>
              <b className={`band-${bandTone(x?.band)}`}>{bandText(x?.band)}</b>
              <small>
                {!has
                  ? "Not in this test"
                  : sk === "listening" || sk === "reading"
                    ? `${x.correct} / ${x.total} correct`
                    : x.band == null
                      ? "Get AI feedback to score"
                      : "From your latest feedback"}
              </small>
            </button>
          );
        })}
        <div className="is-card is-overall">
          <span>Overall</span>
          <b className={`band-${bandTone(data.overall)}`}>{bandText(data.overall)}</b>
          <small>{data.overall == null ? "Needs all four skills" : "Average of the four, rounded"}</small>
        </div>
      </div>
      <p className="muted is-note">Bands are estimates from our practice tests, using the usual IELTS conversion. They are not official IELTS results.</p>

      {sc && objective && (
        <section className="is-review" aria-labelledby="review-h">
          <div className="is-review-head">
            <h2 id="review-h">{skillLabel[tab]} answers</h2>
            <span className="is-tally">
              <span className="st-correct">{sc.correct} correct</span>
              <span className="st-wrong">{sc.wrong} wrong</span>
              <span className="st-blank">{sc.blank} unanswered</span>
            </span>
            <label className="is-reveal">
              <input type="checkbox" checked={reveal} onChange={(e) => setReveal(e.target.checked)} /> Show answers for unanswered
            </label>
          </div>
          <div className="iq-table-wrap">
            <table className="is-table">
              <thead>
                <tr>
                  <th scope="col">Q</th>
                  <th scope="col">Your answer</th>
                  <th scope="col">Correct answer</th>
                  <th scope="col">Result</th>
                </tr>
              </thead>
              <tbody>
                {(sc.results ?? []).map((r) => (
                  <tr key={r.n} className={`st-${r.status}`}>
                    <th scope="row">{r.n}</th>
                    <td>{r.answer || <span className="muted">–</span>}</td>
                    <td>{r.status !== "blank" || reveal ? r.correct.join(" / ") : <span className="muted">Hidden</span>}</td>
                    <td>
                      <span className={`is-status st-${r.status}`}>
                        {r.status === "correct" ? <Icon name="check" size={14} /> : r.status === "wrong" ? <Icon name="x" size={14} /> : null}
                        {r.status === "correct" ? "Correct" : r.status === "wrong" ? "Wrong" : "Unanswered"}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="is-parts">
            {sc.parts.map((p) => (
              <Link key={p.part} className="ielts-btn ielts-btn-light ielts-btn-small" href={`${sectionPath(kind, book, test, tab, p.part)}`}>
                Review {partWord[tab]} {p.part} with the guide
              </Link>
            ))}
          </div>
        </section>
      )}

      {sc && !objective && (
        <section className="is-review" aria-labelledby="review-h">
          <h2 id="review-h">{skillLabel[tab]}</h2>
          <ul className="is-sub">
            {sc.parts.map((p) => (
              <li key={p.part}>
                <span>
                  {partWord[tab]} {p.part}: {p.title}
                </span>
                <b className={`band-${bandTone(p.band)}`}>{bandText(p.band)}</b>
                <Link className="ielts-btn ielts-btn-light ielts-btn-small" href={sectionPath(kind, book, test, tab, p.part)}>
                  {p.band == null ? "Practise and get feedback" : "See feedback"}
                </Link>
              </li>
            ))}
          </ul>
          {tab === "writing" && <p className="muted">Task 2 counts twice as much as Task 1, as in the real test.</p>}
        </section>
      )}
    </div>
  );
}
