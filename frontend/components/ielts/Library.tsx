"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import { type BookKind, ieltsApi, kindLabel, type LibraryBook, partWord, scorePath, sectionPath, type Skill, skillLabel, skills, urlKind } from "@/lib/ielts";
import { IeltsFooter } from "./IeltsShell";
import LastPractice from "./LastPractice";

const skillIcon: Record<Skill, "headphones" | "book" | "pen" | "mic"> = { listening: "headphones", reading: "book", writing: "pen", speaking: "mic" };

export default function Library({ kind }: { kind: BookKind }) {
  const [books, setBooks] = useState<LibraryBook[] | null | undefined>(undefined);
  useEffect(() => {
    ieltsApi<{ books: LibraryBook[] }>("/library")
      .then((d) => setBooks(d.books))
      .catch(() => setBooks(null));
  }, []);
  const list = (books ?? []).filter((b) => b.kind === kind).sort((a, b) => b.number - a.number);
  const newest = list[0]?.id;
  const other: BookKind = kind === "academic" ? "general" : "academic";
  return (
    <>
      <div className="ielts-page il">
        <div className="il-head">
          <div>
            <h1>IELTS {kindLabel(kind)} practice tests</h1>
            <p className="muted">
              {kind === "academic"
                ? "For university study. Every test has four listening parts, three reading passages, two writing tasks and a three-part speaking test."
                : "For work, training and migration. Listening and speaking are the same as Academic; reading and writing use everyday and workplace texts."}
            </p>
          </div>
          <Link className="ielts-btn ielts-btn-light" href={`/ielts/practice${other === "general" ? "/general-training" : ""}`}>
            Switch to {kindLabel(other)}
          </Link>
        </div>
        <LastPractice />
        {books === null && <p className="ielts-error">The tests couldn&apos;t be loaded. Please refresh the page.</p>}
        {books === undefined && (
          <div className="ielts-loading" aria-busy="true">
            <span className="spinner" /> Loading tests…
          </div>
        )}
        {books && list.length === 0 && (
          <div className="il-empty">
            <Icon name="book" size={28} />
            <p>No {kindLabel(kind)} tests yet. New tests are on the way.</p>
          </div>
        )}
        <div className="il-books">
          {list.map((b) => (
            <section key={b.id} className="il-book" aria-labelledby={`book-${b.id}`}>
              <h2 id={`book-${b.id}`}>
                {b.title || `${kindLabel(kind)} ${b.number}`}
                {b.id === newest && (
                  <span className="il-new">
                    <Icon name="sparkle" size={13} /> Newest
                  </span>
                )}
              </h2>
              {b.year && <p className="muted">{b.year}</p>}
              <div className="il-tests">
                {b.tests
                  .slice()
                  .sort((x, y) => x.number - y.number)
                  .map((t) => (
                    <div key={t.id} className="il-test">
                      <h3>{t.title || `Test ${t.number}`}</h3>
                      <ul>
                        {skills.map((sk) => {
                          const parts = t.sections.filter((s) => s.skill === sk).sort((x, y) => x.part - y.part);
                          if (!parts.length) return null;
                          return (
                            <li key={sk}>
                              <Link href={sectionPath(kind, b.number, t.number, sk, parts[0].part)} className="il-skill">
                                <Icon name={skillIcon[sk]} size={16} /> {skillLabel[sk]}
                              </Link>
                              <span className="il-parts">
                                {parts.map((p) => (
                                  <Link key={p.part} href={sectionPath(kind, b.number, t.number, sk, p.part)} title={p.title} aria-label={`${skillLabel[sk]} ${partWord[sk]} ${p.part}: ${p.title}`}>
                                    {p.part}
                                  </Link>
                                ))}
                              </span>
                            </li>
                          );
                        })}
                      </ul>
                      <Link className="il-results" href={scorePath(kind, b.number, t.number)}>
                        <Icon name="trend" size={15} /> Results
                      </Link>
                    </div>
                  ))}
              </div>
            </section>
          ))}
        </div>
        <p className="muted il-foot">
          Looking for {kindLabel(other)}? <Link href={`/ielts/practice${urlKind(other) === "academic" ? "" : "/general-training"}`}>See those tests</Link>.
        </p>
      </div>
      <IeltsFooter />
    </>
  );
}
