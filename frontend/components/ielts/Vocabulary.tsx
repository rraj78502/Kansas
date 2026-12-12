"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import Icon from "@/components/Icon";
import { speak } from "@/components/account/useSpeech";
import { type DictionaryResult, ieltsApi, ieltsPublic, type Starred, type VocabCard } from "@/lib/ielts";
import { useShell } from "./IeltsShell";

export default function Vocabulary() {
  const { student, loaded } = useShell();
  const [words, setWords] = useState<VocabCard[] | null>(null);
  const [starred, setStarred] = useState<Starred[]>([]);
  const [query, setQuery] = useState("");
  const [result, setResult] = useState<DictionaryResult | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [filter, setFilter] = useState("");

  useEffect(() => {
    ieltsPublic<{ words: VocabCard[] }>("/vocabulary")
      .then((d) => setWords(d.words))
      .catch(() => setWords([]));
  }, []);
  useEffect(() => {
    if (!student) return;
    ieltsApi<{ words: Starred[] }>("/starred", { quiet: true })
      .then((d) => setStarred(d.words))
      .catch(() => {});
  }, [student]);

  const starredSet = useMemo(() => new Set(starred.map((s) => s.word)), [starred]);

  async function search(e?: React.FormEvent, word?: string) {
    e?.preventDefault();
    const w = (word ?? query).trim().toLowerCase();
    if (!w) return;
    setQuery(w);
    setBusy(true);
    setError("");
    try {
      setResult(await ieltsPublic<DictionaryResult>(`/dictionary?word=${encodeURIComponent(w)}`));
    } catch (err) {
      setResult(null);
      setError(err instanceof Error ? err.message : "Couldn't look that up.");
    } finally {
      setBusy(false);
    }
  }

  async function toggle(word: string, definition: string, context: string, sectionId?: number) {
    if (!student) {
      window.location.assign(`/account/login?next=${encodeURIComponent("/ielts/vocabulary")}`);
      return;
    }
    try {
      const d = starredSet.has(word)
        ? await ieltsApi<{ words: Starred[] }>(`/starred?word=${encodeURIComponent(word)}`, { method: "DELETE" })
        : await ieltsApi<{ words: Starred[] }>("/starred", { method: "PUT", body: { word, definition, context, sectionId } });
      setStarred(d.words);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }

  const shown = (words ?? []).filter((w) => !filter || w.word.toLowerCase().includes(filter.toLowerCase()));
  const def = result ? (result.curated[0]?.definition ?? result.entry.meanings[0]?.definitions[0]?.definition ?? "") : "";

  return (
    <div className="ielts-page iv">
      <h1>IELTS vocabulary</h1>
      <p className="muted">Look up any word, see how it is used in our passages, and star the ones you want to remember.</p>

      <form className="iv-search" onSubmit={search} role="search">
        <label htmlFor="iv-q" className="sr-only">
          Word
        </label>
        <input id="iv-q" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Type a word, e.g. sustainable" autoComplete="off" maxLength={40} />
        <button className="ielts-btn" disabled={busy || !query.trim()}>
          {busy ? "Looking up…" : "Look up"}
        </button>
      </form>
      {error && <p className="ielts-error">{error}</p>}

      {result && (
        <section className="iv-result" aria-live="polite">
          <div className="ir-dict-head">
            <h2>{result.word}</h2>
            {result.entry.phonetic && <span className="muted">{result.entry.phonetic}</span>}
            <button className="ielts-icon-btn" onClick={() => speak(result.word)} aria-label="Say the word">
              <Icon name="volume" size={17} />
            </button>
            <button
              className={`ielts-icon-btn${starredSet.has(result.word) ? " starred" : ""}`}
              onClick={() => toggle(result.word, def, result.contexts[0]?.sentence ?? "", result.contexts[0]?.sectionId)}
              aria-pressed={starredSet.has(result.word)}
              aria-label={starredSet.has(result.word) ? "Unstar" : "Star this word"}
            >
              <Icon name="star" size={17} />
            </button>
          </div>
          {result.curated.map((c) => (
            <p key={c.source} className="ir-dict-curated">
              <span className="ir-tag">In IELTS</span> {c.definition}
            </p>
          ))}
          {result.entry.meanings.map((m, i) => (
            <div key={i} className="iv-meaning">
              <em>{m.partOfSpeech}</em>
              <ol>
                {m.definitions.map((d, j) => (
                  <li key={j}>
                    {d.definition}
                    {d.example && <span className="muted"> “{d.example}”</span>}
                  </li>
                ))}
              </ol>
            </div>
          ))}
          {result.entry.notFound && result.curated.length === 0 && <p className="muted">No definition found. Check the spelling.</p>}
          {result.contexts.length > 0 && (
            <>
              <h3>In our passages</h3>
              <ul className="iv-contexts">
                {result.contexts.map((c, i) => (
                  <li key={i}>
                    “{c.sentence}” <Link href={c.source}>{c.sourceName}</Link>
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>
      )}

      <section id="starred" className="iv-section">
        <h2>
          <Icon name="star" size={18} /> My starred words
        </h2>
        {loaded && !student && (
          <p className="muted">
            <Link href="/account/login?next=/ielts/vocabulary">Sign in</Link> to star words and build your own list.
          </p>
        )}
        {student && starred.length === 0 && <p className="muted">No starred words yet. Turn on Dictionary while reading and click any word.</p>}
        {starred.length > 0 && (
          <ul className="iv-list">
            {starred.map((s) => (
              <li key={s.word}>
                <div>
                  <button className="iv-word" onClick={() => search(undefined, s.word)}>
                    {s.word}
                  </button>
                  {s.definition && <p>{s.definition}</p>}
                  {s.context && <blockquote>“{s.context}”</blockquote>}
                  {s.source && (
                    <Link href={s.source} className="muted">
                      {s.sourceName}
                    </Link>
                  )}
                </div>
                <button className="ielts-icon-btn starred" onClick={() => toggle(s.word, "", "")} aria-label={`Unstar ${s.word}`}>
                  <Icon name="star" size={16} />
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="iv-section">
        <div className="iv-section-head">
          <h2>
            <Icon name="book" size={18} /> Words from our reading passages
          </h2>
          <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Filter" aria-label="Filter words" />
        </div>
        {words === null && <p className="muted">Loading…</p>}
        {words && words.length === 0 && <p className="muted">No words yet.</p>}
        <ul className="iv-list">
          {shown.map((w, i) => (
            <li key={`${w.word}-${i}`}>
              <div>
                <button className="iv-word" onClick={() => search(undefined, w.word.toLowerCase())}>
                  {w.word}
                </button>
                <p>{w.definition}</p>
                {w.context && <blockquote>“{w.context}”</blockquote>}
                <Link href={w.source} className="muted">
                  {w.sourceName}
                </Link>
              </div>
              <button
                className={`ielts-icon-btn${starredSet.has(w.word.toLowerCase()) ? " starred" : ""}`}
                onClick={() => toggle(w.word.toLowerCase(), w.definition, w.context)}
                aria-pressed={starredSet.has(w.word.toLowerCase())}
                aria-label={`Star ${w.word}`}
              >
                <Icon name="star" size={16} />
              </button>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
