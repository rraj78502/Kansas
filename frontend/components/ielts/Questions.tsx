"use client";

import { Fragment } from "react";
import { type Group, type Inline, type MarkResult, parseTemplate } from "@/lib/ielts";
import { PlanView } from "./Diagrams";

type Props = {
  groups: Group[];
  answers: Record<string, string>;
  onAnswer: (n: number, value: string) => void;
  /** URL of a group's picture (map, plan, diagram), by group index. */
  imageUrl?: (groupIndex: number) => string;
  /** After marking: colour each question. */
  results?: Record<number, MarkResult>;
  readOnly?: boolean;
};

const tfng = ["TRUE", "FALSE", "NOT GIVEN"];
const ynng = ["YES", "NO", "NOT GIVEN"];

export default function Questions({ groups, answers, onAnswer, imageUrl, results, readOnly }: Props) {
  const status = (n: number) => results?.[n]?.status;
  return (
    <div className="iq">
      {groups.map((g, gi) => (
        <section key={gi} className="iq-group" id={`q-group-${g.from}`} aria-labelledby={`q-head-${g.from}`}>
          <h3 id={`q-head-${g.from}`} className="iq-head">
            Questions {g.from}
            {g.to > g.from && `–${g.to}`}
          </h3>
          {g.instructions && <p className="iq-instructions">{g.instructions}</p>}
          {g.title && g.type !== "gap" && !g.plan && <h4 className="iq-title">{g.title}</h4>}
          {g.imageFile && imageUrl && (
            // eslint-disable-next-line @next/next/no-img-element
            <img className="iq-image" src={imageUrl(gi)} alt={g.title || `Picture for questions ${g.from} to ${g.to}`} />
          )}
          {g.plan && <PlanView plan={g.plan} title={g.title} />}
          {g.type === "gap" && <GapTemplate group={g} answers={answers} onAnswer={onAnswer} status={status} readOnly={readOnly} />}
          {(g.type === "tfng" || g.type === "ynng") && (
            <ol className="iq-items">
              {(g.items ?? []).map((it) => (
                <li key={it.n} id={`q-${it.n}`} className={`iq-item ${status(it.n) ?? ""}`}>
                  <Num n={it.n} />
                  <div className="iq-item-body">
                    <p>{it.text}</p>
                    <div className="iq-choice-row" role="radiogroup" aria-label={`Question ${it.n}`}>
                      {(g.type === "tfng" ? tfng : ynng).map((v) => (
                        <label key={v} className={`iq-pill${answers[it.n] === v ? " on" : ""}`}>
                          <input
                            type="radio"
                            name={`q${it.n}`}
                            value={v}
                            checked={answers[it.n] === v}
                            onChange={() => onAnswer(it.n, v)}
                            disabled={readOnly}
                          />
                          {v}
                        </label>
                      ))}
                    </div>
                  </div>
                </li>
              ))}
            </ol>
          )}
          {g.type === "mcq" && (
            <ol className="iq-items">
              {(g.items ?? []).map((it) => (
                <li key={it.n} id={`q-${it.n}`} className={`iq-item ${status(it.n) ?? ""}`}>
                  <Num n={it.n} />
                  <div className="iq-item-body">
                    <p>{it.text}</p>
                    <div className="iq-options" role="radiogroup" aria-label={`Question ${it.n}`}>
                      {(it.options ?? []).map((o) => (
                        <label key={o.key} className={`iq-option${answers[it.n] === o.key ? " on" : ""}`}>
                          <input
                            type="radio"
                            name={`q${it.n}`}
                            value={o.key}
                            checked={answers[it.n] === o.key}
                            onChange={() => onAnswer(it.n, o.key)}
                            disabled={readOnly}
                          />
                          <b>{o.key}</b> <span>{o.text}</span>
                        </label>
                      ))}
                    </div>
                  </div>
                </li>
              ))}
            </ol>
          )}
          {g.type === "multi" && <Multi group={g} answers={answers} onAnswer={onAnswer} status={status} readOnly={readOnly} />}
          {g.type === "match" && (
            <>
              {(g.options ?? []).some((o) => o.text) && (
              <div className="iq-option-box">
                {g.optionsTitle && <h4>{g.optionsTitle}</h4>}
                <dl>
                  {(g.options ?? []).map((o) => (
                    <div key={o.key}>
                      <dt>{o.key}</dt>
                      <dd>{o.text}</dd>
                    </div>
                  ))}
                </dl>
              </div>
              )}
              <ol className="iq-items">
                {(g.items ?? []).map((it) => (
                  <li key={it.n} id={`q-${it.n}`} className={`iq-item iq-match ${status(it.n) ?? ""}`}>
                    <Num n={it.n} />
                    <p>{it.text}</p>
                    <select
                      value={answers[it.n] ?? ""}
                      onChange={(e) => onAnswer(it.n, e.target.value)}
                      aria-label={`Question ${it.n}: ${it.text}`}
                      disabled={readOnly}
                    >
                      <option value="">Choose</option>
                      {(g.options ?? []).map((o) => (
                        <option key={o.key} value={o.key}>
                          {o.key}
                        </option>
                      ))}
                    </select>
                  </li>
                ))}
              </ol>
            </>
          )}
        </section>
      ))}
    </div>
  );
}

function Num({ n }: { n: number }) {
  return (
    <span className="iq-num" aria-hidden="true">
      {n}
    </span>
  );
}

function GapTemplate({
  group,
  answers,
  onAnswer,
  status,
  readOnly,
}: {
  group: Group;
  answers: Record<string, string>;
  onAnswer: (n: number, v: string) => void;
  status: (n: number) => string | undefined;
  readOnly?: boolean;
}) {
  const inline = (parts: Inline[]) =>
    parts.map((p, i) =>
      p.t === "blank" ? (
        <span key={i} className={`iq-blank ${status(p.n) ?? ""}`} id={`q-${p.n}`}>
          <Num n={p.n} />
          <input
            value={answers[p.n] ?? ""}
            onChange={(e) => onAnswer(p.n, e.target.value)}
            aria-label={`Question ${p.n}`}
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            maxLength={100}
            readOnly={readOnly}
          />
        </span>
      ) : p.t === "bold" ? (
        <strong key={i}>{p.v}</strong>
      ) : (
        <Fragment key={i}>{p.v}</Fragment>
      ),
    );
  const blocks = parseTemplate(group.template ?? "");
  const out: React.ReactNode[] = [];
  let bullets: React.ReactNode[] = [];
  let flow: React.ReactNode[] = [];
  const flush = () => {
    if (bullets.length) out.push(<ul key={`ul${out.length}`}>{bullets}</ul>);
    if (flow.length) out.push(<ol key={`fl${out.length}`} className="iq-flow">{flow}</ol>);
    bullets = [];
    flow = [];
  };
  blocks.forEach((b, i) => {
    if (b.kind === "bullet") {
      if (flow.length) flush();
      bullets.push(<li key={i}>{inline(b.parts)}</li>);
      return;
    }
    if (b.kind === "flow") {
      if (bullets.length) flush();
      flow.push(<li key={i}>{inline(b.parts)}</li>);
      return;
    }
    flush();
    if (b.kind === "heading") out.push(<h4 key={i}>{inline(b.parts)}</h4>);
    else if (b.kind === "para") out.push(<p key={i}>{inline(b.parts)}</p>);
    else
      out.push(
        <div key={i} className="iq-table-wrap">
          <table className="iq-table">
            <thead>
              <tr>
                {b.rows[0].map((c, j) => (
                  <th key={j}>{inline(c)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {b.rows.slice(1).map((r, ri) => (
                <tr key={ri}>
                  {r.map((c, j) => (
                    <td key={j}>{inline(c)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
  });
  flush();
  return (
    <div className="iq-gap">
      {group.title && <h4 className="iq-title">{group.title}</h4>}
      {out}
    </div>
  );
}

/** "Choose TWO letters": each chosen letter fills the next question number. */
function Multi({
  group,
  answers,
  onAnswer,
  status,
  readOnly,
}: {
  group: Group;
  answers: Record<string, string>;
  onAnswer: (n: number, v: string) => void;
  status: (n: number) => string | undefined;
  readOnly?: boolean;
}) {
  const count = group.to - group.from + 1;
  const chosen: string[] = [];
  for (let n = group.from; n <= group.to; n++) if (answers[n]) chosen.push(answers[n]);
  const toggle = (key: string) => {
    let next = chosen.includes(key) ? chosen.filter((k) => k !== key) : [...chosen, key];
    if (next.length > count) next = next.slice(next.length - count);
    next.sort();
    for (let i = 0; i < count; i++) onAnswer(group.from + i, next[i] ?? "");
  };
  const words = ["", "ONE", "TWO", "THREE", "FOUR", "FIVE"];
  const st = [...Array(count)].map((_, i) => status(group.from + i)).filter(Boolean);
  return (
    <div className={`iq-item iq-multi ${st.length ? (st.every((s) => s === "correct") ? "correct" : st.some((s) => s === "correct") ? "partial" : "wrong") : ""}`}>
      <span className="iq-num iq-num-range" aria-hidden="true">
        {group.from}–{group.to}
      </span>
      <div className="iq-item-body">
        <p>{group.prompt}</p>
        <p className="iq-hint">
          Choose {words[count] ?? count} letters ({chosen.length} chosen).
        </p>
        <div className="iq-options" role="group" aria-label={`Questions ${group.from} to ${group.to}`}>
          {(group.options ?? []).map((o) => (
            <label key={o.key} className={`iq-option${chosen.includes(o.key) ? " on" : ""}`}>
              <input type="checkbox" checked={chosen.includes(o.key)} onChange={() => toggle(o.key)} disabled={readOnly} />
              <b>{o.key}</b> <span>{o.text}</span>
            </label>
          ))}
        </div>
        {[...Array(count)].map((_, i) => (
          <span key={i} id={`q-${group.from + i}`} />
        ))}
      </div>
    </div>
  );
}
