"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Icon from "@/components/Icon";
import {
  type BookKind,
  formatClock,
  ieltsApi,
  mockMinutes,
  type Note,
  numbersOf,
  partWord,
  scorePath,
  sectionName,
  sectionPath,
  type SectionPage,
  type Skill,
  skillLabel,
  skills,
} from "@/lib/ielts";
import AudioPlayer, { Audioscript, type PlayerHandle } from "./AudioPlayer";
import { useShell } from "./IeltsShell";
import Passage, { DictionaryPopover, type Lookup } from "./Passage";
import Questions from "./Questions";
import SpeakingView from "./SpeakingView";
import WritingView from "./WritingView";

type View = "split" | "stacked";
const PREFS = "kansas-ielts-prefs";
type Prefs = { view: View; guided: boolean; dictionary: boolean; font: number };
const defaultPrefs: Prefs = { view: "split", guided: false, dictionary: false, font: 17 };

const mockKey = (testId: number, skill: Skill) => `kansas-ielts-mock-${testId}-${skill}`;

export default function Player({ kind, book, test, skill, part }: { kind: BookKind; book: number; test: number; skill: Skill; part: number }) {
  const router = useRouter();
  const { setCenter } = useShell();
  const [page, setPage] = useState<SectionPage | null>(null);
  const [error, setError] = useState("");
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [saveState, setSaveState] = useState<"saved" | "saving" | "error">("saved");
  const [notes, setNotes] = useState<Note[]>([]);
  const [prefs, setPrefs] = useState<Prefs>(defaultPrefs);
  const [noteMode, setNoteMode] = useState(false);
  const [lookup, setLookup] = useState<Lookup | null>(null);
  const [starred, setStarred] = useState<Set<string>>(new Set());
  const [active, setActive] = useState<number | null>(null);
  const [line, setLine] = useState(-1);
  const [scriptOpen, setScriptOpen] = useState(false);
  const [mockEnds, setMockEnds] = useState<number | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const [confirmClear, setConfirmClear] = useState<"part" | "all" | null>(null);
  const player = useRef<PlayerHandle>(null);
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const answersRef = useRef(answers);
  answersRef.current = answers;
  const split = useRef<HTMLDivElement>(null);
  const [splitAt, setSplitAt] = useState(50);

  const objective = skill === "listening" || skill === "reading";

  // ---- Load ----
  useEffect(() => {
    try {
      const p = JSON.parse(localStorage.getItem(PREFS) ?? "{}");
      setPrefs({ ...defaultPrefs, ...p });
    } catch {
      // defaults
    }
  }, []);
  const updatePrefs = (p: Partial<Prefs>) => {
    const next = { ...prefs, ...p };
    setPrefs(next);
    try {
      localStorage.setItem(PREFS, JSON.stringify(next));
    } catch {
      // not saved
    }
  };

  useEffect(() => {
    let live = true;
    setPage(null);
    setError("");
    setLookup(null);
    setLine(-1);
    setNoteMode(false);
    ieltsApi<SectionPage>(`/practice/${kind === "general" ? "general-training" : "academic"}/${book}/${test}/${skill}/${part}`)
      .then((d) => {
        if (!live) return;
        setPage(d);
        setAnswers(d.answers ?? {});
        setNotes(d.notes ?? []);
        ieltsApi("/last", { method: "PUT", body: { path: sectionPath(kind, book, test, skill, part), label: sectionName(kind, book, test, skill, part) }, quiet: true }).catch(
          () => {},
        );
        try {
          const ends = Number(sessionStorage.getItem(mockKey(d.test.testId, skill)));
          setMockEnds(ends > Date.now() - 1000 ? ends : null);
        } catch {
          setMockEnds(null);
        }
      })
      .catch((e) => live && setError(e instanceof Error ? e.message : "This part isn't available."));
    return () => {
      live = false;
    };
  }, [kind, book, test, skill, part]);

  useEffect(() => {
    if (skill !== "reading") return;
    ieltsApi<{ words: { word: string }[] }>("/starred", { quiet: true })
      .then((d) => setStarred(new Set(d.words.map((w) => w.word))))
      .catch(() => {});
  }, [skill]);

  // ---- Answers ----
  const flush = useCallback(async () => {
    if (!page || !objective) return;
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = null;
    setSaveState("saving");
    try {
      await ieltsApi(`/tests/${page.test.testId}/answers/${skill}`, { method: "PUT", body: { answers: answersRef.current }, quiet: true });
      setSaveState("saved");
    } catch {
      setSaveState("error");
    }
  }, [page, objective, skill]);

  const onAnswer = useCallback(
    (n: number, v: string) => {
      setAnswers((a) => {
        const next = { ...a };
        if (v) next[n] = v;
        else delete next[n];
        return next;
      });
      setSaveState("saving");
      if (saveTimer.current) clearTimeout(saveTimer.current);
      saveTimer.current = setTimeout(() => void flush(), 800);
    },
    [flush],
  );

  // Save before leaving the page.
  useEffect(() => {
    const before = (e: BeforeUnloadEvent) => {
      if (saveTimer.current) {
        void flush();
        e.preventDefault();
      }
    };
    window.addEventListener("beforeunload", before);
    return () => window.removeEventListener("beforeunload", before);
  }, [flush]);
  useEffect(() => () => {
    if (saveTimer.current) void flush();
  }, [flush]);

  const nums = useMemo(() => numbersOf(page?.section.data.groups), [page]);
  function clear(which: "part" | "all") {
    const next = which === "all" ? {} : Object.fromEntries(Object.entries(answers).filter(([k]) => !nums.includes(Number(k))));
    setAnswers(next);
    answersRef.current = next;
    void flush();
    setConfirmClear(null);
  }

  // ---- Notes ----
  const notesTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  function changeNotes(n: Note[]) {
    setNotes(n);
    if (!page) return;
    if (notesTimer.current) clearTimeout(notesTimer.current);
    notesTimer.current = setTimeout(() => {
      ieltsApi(`/sections/${page.section.id}/notes`, { method: "PUT", body: { notes: n }, quiet: true }).catch(() => setSaveState("error"));
    }, 500);
  }

  // ---- Mock test ----
  const minutes = mockMinutes[skill];
  const mock = mockEnds !== null;
  useEffect(() => {
    if (!mock) return;
    const t = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(t);
  }, [mock]);
  const left = mockEnds ? Math.max(0, Math.round((mockEnds - now) / 1000)) : 0;
  const finishing = useRef(false);
  const finish = useCallback(async () => {
    if (!page || finishing.current) return;
    finishing.current = true;
    await flush();
    try {
      sessionStorage.removeItem(mockKey(page.test.testId, skill));
    } catch {
      // ignore
    }
    router.push(`${scorePath(kind, book, test)}?skill=${skill}`);
  }, [page, flush, skill, router, kind, book, test]);
  useEffect(() => {
    if (mock && left === 0) void finish();
  }, [mock, left, finish]);

  const toggleMock = useCallback(() => {
    if (!page || !minutes) return;
    const key = mockKey(page.test.testId, skill);
    if (mock) {
      if (!window.confirm("Stop the mock test? Your answers are kept.")) return;
      sessionStorage.removeItem(key);
      setMockEnds(null);
      return;
    }
    if (!window.confirm(`Start a ${minutes}-minute mock ${skillLabel[skill].toLowerCase()} test? Guides and the audioscript are hidden, and your answers are marked when time runs out.`))
      return;
    const ends = Date.now() + minutes * 60_000;
    try {
      sessionStorage.setItem(key, String(ends));
    } catch {
      // timer still runs for this page
    }
    setNow(Date.now());
    setMockEnds(ends);
    setScriptOpen(false);
    setNoteMode(false);
    if (part !== 1) router.push(sectionPath(kind, book, test, skill, 1));
  }, [page, minutes, skill, mock, part, router, kind, book, test]);

  // Top bar: test name, mock switch and timer.
  useEffect(() => {
    if (!page) {
      setCenter(null);
      return;
    }
    setCenter(
      <div className="ip-center">
        <span className="ip-name">{sectionName(kind, book, test, skill, part)}</span>
        {minutes && (
          <label className="ip-mock">
            <input type="checkbox" role="switch" checked={mock} onChange={toggleMock} /> <span>Mock test</span>
          </label>
        )}
        {mock && (
          <span className={`ip-timer${left < 300 ? " low" : ""}`} role="timer" aria-label={`${Math.ceil(left / 60)} minutes left`}>
            <Icon name="clock" size={15} /> {formatClock(left)}
          </span>
        )}
      </div>,
    );
  }, [page, kind, book, test, skill, part, minutes, mock, left, toggleMock, setCenter]);
  useEffect(() => () => setCenter(null), [setCenter]);

  // ---- Split resize ----
  function startDrag(e: React.PointerEvent) {
    const box = split.current?.getBoundingClientRect();
    if (!box) return;
    (e.target as HTMLElement).setPointerCapture(e.pointerId);
    const move = (ev: PointerEvent) => setSplitAt(Math.max(25, Math.min(75, ((ev.clientX - box.left) / box.width) * 100)));
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  }

  const onFocusQuestion = (e: React.FocusEvent) => {
    const el = (e.target as HTMLElement).closest("[id^='q-']");
    const n = el ? Number(el.id.slice(2)) : NaN;
    if (Number.isFinite(n)) setActive(n);
  };

  if (error)
    return (
      <div className="ielts-page ip-missing">
        <h1>Not available</h1>
        <p>{error}</p>
        <Link className="ielts-btn" href={kind === "general" ? "/ielts/practice/general-training" : "/ielts/practice"}>
          Back to the tests
        </Link>
      </div>
    );
  if (!page)
    return (
      <div className="ielts-loading" aria-busy="true">
        <span className="spinner" /> Loading…
      </div>
    );

  const data = page.section.data;
  const sid = page.section.id;
  const guided = prefs.guided && !mock;
  const outline = page.outline[skill] ?? [];
  const media = (f: string) => `/api/ielts/media/${sid}/${f}`;

  const questions = data.groups && data.groups.length > 0 && (
    <div className="ip-questions" onFocus={onFocusQuestion} style={{ fontSize: prefs.font }}>
      <Questions groups={data.groups} answers={answers} onAnswer={onAnswer} imageUrl={(i) => media(`group-${i}`)} />
    </div>
  );

  return (
    <div className={`ip ip-${skill}`}>
      {objective && (
        <div className="ip-toolbar" role="toolbar" aria-label="Reading tools">
          <h1 className="ip-title">
            <span className="muted">
              {partWord[skill]} {part}
            </span>{" "}
            {data.title}
          </h1>
          <div className="ip-tools">
            {skill === "reading" && (
              <>
                <button
                  className={`ielts-icon-btn${prefs.view === "split" ? " on" : ""}`}
                  onClick={() => updatePrefs({ view: prefs.view === "split" ? "stacked" : "split" })}
                  aria-label={prefs.view === "split" ? "Show passage above questions" : "Show passage beside questions"}
                  title={prefs.view === "split" ? "Side by side" : "One column"}
                >
                  <Icon name={prefs.view === "split" ? "columns" : "rows"} size={18} />
                </button>
                <button
                  className={`ip-tool${noteMode ? " on" : ""}`}
                  onClick={() => setNoteMode(!noteMode)}
                  aria-pressed={noteMode}
                  title="Select text in the passage to highlight it or add a note"
                >
                  <Icon name="pen" size={16} /> Notes
                </button>
                <button
                  className={`ip-tool${prefs.dictionary ? " on" : ""}`}
                  onClick={() => updatePrefs({ dictionary: !prefs.dictionary })}
                  aria-pressed={prefs.dictionary}
                  title="Click any word in the passage to look it up"
                >
                  <Icon name="book" size={16} /> Dictionary
                </button>
              </>
            )}
            {!mock && (
              <button
                className={`ip-tool${prefs.guided ? " on" : ""}`}
                onClick={() => updatePrefs({ guided: !prefs.guided })}
                aria-pressed={prefs.guided}
                title={skill === "reading" ? "Show where each answer is in the passage" : "Show where each answer is in the audioscript"}
              >
                <Icon name="bulb" size={16} /> Guide
              </button>
            )}
            <span className="ip-font" role="group" aria-label="Text size">
              <button className="ielts-icon-btn" onClick={() => updatePrefs({ font: Math.max(14, prefs.font - 1) })} aria-label="Smaller text">
                A-
              </button>
              <button className="ielts-icon-btn" onClick={() => updatePrefs({ font: Math.min(24, prefs.font + 1) })} aria-label="Larger text">
                A+
              </button>
            </span>
          </div>
        </div>
      )}

      {skill === "reading" && (
        <div
          ref={split}
          className={`ip-body ip-${prefs.view}`}
          style={prefs.view === "split" ? ({ gridTemplateColumns: `${splitAt}fr 10px ${100 - splitAt}fr` } as React.CSSProperties) : undefined}
        >
          <article className="ip-passage" style={{ fontSize: prefs.font }}>
            {data.intro && <p className="ip-intro">{data.intro}</p>}
            <h2>{data.title}</h2>
            <Passage
              paragraphs={data.paragraphs ?? []}
              guide={data.guide}
              guided={guided}
              notes={notes}
              noteMode={noteMode}
              dictionary={prefs.dictionary}
              onNotesChange={changeNotes}
              onLookup={setLookup}
              activeQuestion={active}
            />
          </article>
          {prefs.view === "split" && (
            <div className="ip-divider" role="separator" aria-orientation="vertical" onPointerDown={startDrag}>
              <span />
            </div>
          )}
          {questions}
        </div>
      )}

      {skill === "listening" && (
        <div className="ip-body ip-stacked ip-listen">
          <div className="ip-audio">
            {data.intro && <p className="ip-intro">{data.intro}</p>}
            <AudioPlayer
              key={sid}
              ref={player}
              src={data.audioFile ? media("audio") : undefined}
              script={data.script ?? []}
              onLine={setLine}
              hint="Read the questions before you play the recording. In the real test you hear it once, so try not to pause or replay."
            />
            {!mock && (data.script?.length ?? 0) > 0 && (
              <div className="ip-script">
                <button className="ip-script-toggle" onClick={() => setScriptOpen(!scriptOpen)} aria-expanded={scriptOpen}>
                  <Icon name="file" size={16} /> {scriptOpen ? "Hide" : "Show"} audioscript <Icon name="chevronDown" size={15} />
                </button>
                {scriptOpen && <Audioscript script={data.script ?? []} current={line} guide={data.guide} guided={guided} onPick={(i) => player.current?.seekLine(i)} />}
              </div>
            )}
          </div>
          {questions}
        </div>
      )}

      {skill === "writing" && data.writing && (
        <div className="ip-body ip-solo">
          <h1 className="ip-title">
            Writing Task {part}
            <span className="muted"> · {data.title}</span>
          </h1>
          <WritingView
            key={sid}
            sectionId={sid}
            task={part}
            writing={data.writing}
            imageUrl={data.writing.imageFile ? media("image") : undefined}
            draft={page.draft ?? ""}
            feedback={page.feedback ?? []}
            limits={page.limits ?? { used: 0, max: 0, window: "", available: false }}
          />
        </div>
      )}

      {skill === "speaking" && data.speaking && (
        <div className="ip-body ip-solo">
          <h1 className="ip-title">
            Speaking Part {part}
            <span className="muted"> · {data.title}</span>
          </h1>
          <SpeakingView
            key={sid}
            sectionId={sid}
            part={part}
            speaking={data.speaking}
            feedback={page.feedback ?? []}
            limits={page.limits ?? { used: 0, max: 0, window: "", available: false }}
          />
        </div>
      )}

      {lookup && <DictionaryPopover lookup={lookup} sectionId={sid} starred={starred} onStarredChange={setStarred} onClose={() => setLookup(null)} />}

      {/* ---- Bottom bar ---- */}
      <nav className="ip-bottom" aria-label="Test navigation">
        {!mock && (
          <div className="ip-skills">
            {skills.map((s) =>
              page.outline[s]?.length ? (
                <Link key={s} href={sectionPath(kind, book, test, s, 1)} className={s === skill ? "on" : ""} aria-current={s === skill ? "page" : undefined}>
                  {skillLabel[s]}
                </Link>
              ) : null,
            )}
          </div>
        )}
        <div className="ip-parts">
          {outline.map((p) => (
            <div key={p.part} className={`ip-part${p.part === part ? " on" : ""}`}>
              <Link href={sectionPath(kind, book, test, skill, p.part)} aria-current={p.part === part ? "page" : undefined} onClick={() => void flush()}>
                {partWord[skill]} {p.part}
                {objective && p.to >= p.from && (
                  <small>
                    {" "}
                    {[...Array(p.to - p.from + 1)].filter((_, i) => answers[p.from + i]).length}/{p.to - p.from + 1}
                  </small>
                )}
              </Link>
              {objective && p.part === part && (
                <span className="ip-qnav">
                  {nums.map((n) => (
                    <a
                      key={n}
                      href={`#q-${n}`}
                      className={`${answers[n] ? "done" : ""}${active === n ? " on" : ""}`}
                      aria-label={`Question ${n}${answers[n] ? ", answered" : ""}`}
                      onClick={(e) => {
                        e.preventDefault();
                        const el = document.getElementById(`q-${n}`);
                        el?.scrollIntoView({ block: "center", behavior: "smooth" });
                        (el?.querySelector("input,select") as HTMLElement | null)?.focus({ preventScroll: true });
                        setActive(n);
                      }}
                    >
                      {n}
                    </a>
                  ))}
                </span>
              )}
            </div>
          ))}
        </div>
        <div className="ip-actions">
          {objective && (
            <>
              <span className={`ip-saved ${saveState}`} aria-live="polite">
                {saveState === "saving" ? "Saving…" : saveState === "saved" ? "Saved" : "Not saved"}
              </span>
              <button className="ielts-btn ielts-btn-light ielts-btn-small" onClick={() => setConfirmClear("part")} title="Clear this part's answers">
                <Icon name="eraser" size={15} /> Clear
              </button>
              <button className="ielts-btn ielts-btn-small" onClick={() => void finish()}>
                {mock ? "Submit" : "Check answers"} <Icon name="arrow" size={15} />
              </button>
            </>
          )}
          {!objective && (
            <Link className="ielts-btn ielts-btn-small ielts-btn-light" href={scorePath(kind, book, test)}>
              Test results
            </Link>
          )}
        </div>
      </nav>

      {confirmClear && (
        <div className="ip-modal" role="dialog" aria-modal="true" aria-labelledby="clear-title">
          <div>
            <h2 id="clear-title">Clear answers?</h2>
            <p>Remove your answers for this {partWord[skill].toLowerCase()}, or for every {partWord[skill].toLowerCase()} of this {skillLabel[skill].toLowerCase()} test.</p>
            <div className="ip-modal-row">
              <button className="ielts-btn ielts-btn-light" onClick={() => setConfirmClear(null)} autoFocus>
                Cancel
              </button>
              <button className="ielts-btn ielts-btn-light" onClick={() => clear("all")}>
                Clear all {partWord[skill].toLowerCase()}s
              </button>
              <button className="ielts-btn ielts-btn-danger" onClick={() => clear("part")}>
                Clear this {partWord[skill].toLowerCase()}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
