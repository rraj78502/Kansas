"use client";

import { useEffect, useRef, useState } from "react";
import Icon from "@/components/Icon";
import { speak } from "@/components/account/useSpeech";
import { type DictionaryResult, guideRanges, type GuideRef, ieltsApi, ieltsPublic, type Note, type Paragraph } from "@/lib/ielts";

// ---- Text with highlights and numbered markers ----

export type Mark = { start: number; end: number; cls: string; marker?: string; title?: string; onClick?: () => void };

export function MarkedText({ text, marks }: { text: string; marks: Mark[] }) {
  if (marks.length === 0) return <>{text}</>;
  const cuts = new Set<number>([0, text.length]);
  for (const m of marks) {
    cuts.add(Math.max(0, Math.min(text.length, m.start)));
    cuts.add(Math.max(0, Math.min(text.length, m.end)));
  }
  const points = [...cuts].sort((a, b) => a - b);
  const out: React.ReactNode[] = [];
  for (let i = 0; i < points.length - 1; i++) {
    const a = points[i];
    const b = points[i + 1];
    for (const m of marks) {
      if (m.marker && m.start === a) {
        out.push(
          <span key={`m${a}-${m.marker}`} className="ir-marker" data-ignore="1" aria-label={`Answer to question ${m.marker}`}>
            {m.marker}
          </span>,
        );
      }
    }
    const on = marks.filter((m) => m.start <= a && m.end >= b);
    const seg = text.slice(a, b);
    if (on.length === 0) out.push(seg);
    else {
      const click = on.find((m) => m.onClick)?.onClick;
      out.push(
        <span key={a} className={on.map((m) => m.cls).join(" ")} title={on.find((m) => m.title)?.title} onClick={click}>
          {seg}
        </span>,
      );
    }
  }
  return <>{out}</>;
}

/** Character offset of (node, offset) inside container, ignoring markers. */
export function offsetIn(container: Element, node: Node, offset: number): number {
  if (node.nodeType !== Node.TEXT_NODE) {
    // Selection ends on an element: count the text before its offset-th child.
    let total = 0;
    const kids = Array.from(node.childNodes).slice(0, offset);
    for (const k of kids) if (!(k as Element).closest?.("[data-ignore]")) total += k.textContent?.length ?? 0;
    return (node === container ? 0 : offsetIn(container, node, 0)) + total;
  }
  let total = 0;
  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT, {
    acceptNode: (n) => (n.parentElement?.closest("[data-ignore]") ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
  });
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    if (n === node) return total + offset;
    total += n.textContent?.length ?? 0;
  }
  return total;
}

/** The sentence of text around position i. */
export function sentenceAt(text: string, i: number) {
  let a = i;
  while (a > 0 && !/[.!?]/.test(text[a - 1])) a--;
  let b = i;
  while (b < text.length && !/[.!?]/.test(text[b])) b++;
  return text.slice(a, Math.min(text.length, b + 1)).trim();
}

/** The word at a screen point, with its paragraph offset. */
export function wordAtPoint(x: number, y: number): { node: Text; start: number; end: number; word: string } | null {
  const doc = document as Document & { caretPositionFromPoint?: (x: number, y: number) => { offsetNode: Node; offset: number } | null };
  let node: Node | null = null;
  let off = 0;
  if (doc.caretPositionFromPoint) {
    const p = doc.caretPositionFromPoint(x, y);
    if (p) [node, off] = [p.offsetNode, p.offset];
  } else if (document.caretRangeFromPoint) {
    const r = document.caretRangeFromPoint(x, y);
    if (r) [node, off] = [r.startContainer, r.startOffset];
  }
  if (!node || node.nodeType !== Node.TEXT_NODE || node.parentElement?.closest("[data-ignore]")) return null;
  const text = node.textContent ?? "";
  const isWord = (c: string | undefined) => !!c && /[A-Za-z'’-]/.test(c);
  let a = off;
  let b = off;
  while (a > 0 && isWord(text[a - 1])) a--;
  while (b < text.length && isWord(text[b])) b++;
  const word = text.slice(a, b).replace(/^['’-]+|['’-]+$/g, "");
  if (!/^[A-Za-z][A-Za-z'’-]{0,39}$/.test(word)) return null;
  return { node: node as Text, start: a, end: b, word };
}

export type Lookup = { word: string; context: string; x: number; y: number };

type Props = {
  paragraphs: Paragraph[];
  guide?: Record<string, GuideRef>;
  guided: boolean;
  notes: Note[];
  noteMode: boolean;
  dictionary: boolean;
  onNotesChange: (notes: Note[]) => void;
  onLookup: (l: Lookup) => void;
  activeQuestion?: number | null;
};

const colors: Note["color"][] = ["yellow", "green", "pink", "blue"];

export default function Passage({ paragraphs, guide, guided, notes, noteMode, dictionary, onNotesChange, onLookup, activeQuestion }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const [pending, setPending] = useState<{ para: number; start: number; end: number; x: number; y: number } | null>(null);
  const [noteText, setNoteText] = useState("");
  const [openNote, setOpenNote] = useState<{ index: number } | null>(null);
  const ranges = guided ? guideRanges(guide, paragraphs.map((p) => p.text)) : {};

  useEffect(() => {
    if (!noteMode) setPending(null);
  }, [noteMode]);

  function onMouseUp() {
    if (!noteMode) return;
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || !sel.anchorNode || !sel.focusNode) return;
    const pa = (sel.anchorNode.parentElement ?? (sel.anchorNode as Element)).closest?.("[data-para]");
    const pf = (sel.focusNode.parentElement ?? (sel.focusNode as Element)).closest?.("[data-para]");
    if (!pa || pa !== pf) return; // one paragraph at a time
    let start = offsetIn(pa, sel.anchorNode, sel.anchorOffset);
    let end = offsetIn(pa, sel.focusNode, sel.focusOffset);
    if (start > end) [start, end] = [end, start];
    // Snap to whole words, so a quick drag doesn't cut words in half.
    const text = paragraphs[Number(pa.getAttribute("data-para"))]?.text ?? "";
    const inWord = (c: string | undefined) => !!c && /[\p{L}\p{N}'’-]/u.test(c);
    while (start > 0 && inWord(text[start - 1]) && inWord(text[start])) start--;
    while (end < text.length && inWord(text[end]) && inWord(text[end - 1])) end++;
    while (start < end && /\s/.test(text[start])) start++;
    while (end > start && /\s/.test(text[end - 1])) end--;
    if (end - start < 1) return;
    const rect = sel.getRangeAt(0).getBoundingClientRect();
    setNoteText("");
    setPending({ para: Number(pa.getAttribute("data-para")), start, end, x: rect.left + rect.width / 2, y: rect.bottom });
  }

  function addNote(color: Note["color"]) {
    if (!pending) return;
    onNotesChange([...notes, { para: pending.para, start: pending.start, end: pending.end, color, note: noteText.trim() }]);
    setPending(null);
    window.getSelection()?.removeAllRanges();
  }

  function onClick(e: React.MouseEvent) {
    if (!dictionary || noteMode) return;
    const w = wordAtPoint(e.clientX, e.clientY);
    if (!w) return;
    const para = w.node.parentElement?.closest("[data-para]");
    const text = para ? paragraphs[Number(para.getAttribute("data-para"))]?.text ?? "" : "";
    const at = para ? offsetIn(para, w.node, w.start) : 0;
    onLookup({ word: w.word, context: sentenceAt(text, at), x: e.clientX, y: e.clientY });
  }

  return (
    <div className={`ir-passage${dictionary ? " dict-on" : ""}${noteMode ? " note-on" : ""}`} ref={ref} onMouseUp={onMouseUp} onClick={onClick}>
      {paragraphs.map((p, i) => {
        const marks: Mark[] = [];
        for (const r of ranges[i] ?? []) {
          marks.push({ start: r.start, end: r.end, cls: `ir-guide${activeQuestion === r.n ? " active" : ""}`, marker: String(r.n) });
        }
        notes.forEach((n, ni) => {
          if (n.para === i)
            marks.push({
              start: n.start,
              end: n.end,
              cls: `ir-note ir-note-${n.color}${n.note ? " has-note" : ""}`,
              title: n.note || undefined,
              onClick: () => {
                if (!dictionary || noteMode) setOpenNote({ index: ni });
              },
            });
        });
        return (
          <p key={i} className="ir-para" data-para={i}>
            {p.label && (
              <span className="ir-label" data-ignore="1">
                {p.label}
              </span>
            )}
            <MarkedText text={p.text} marks={marks} />
          </p>
        );
      })}

      {pending && (
        <div className="ir-pop" style={popStyle(pending.x, pending.y)} onMouseUp={(e) => e.stopPropagation()} onClick={(e) => e.stopPropagation()}>
          <input
            autoFocus
            value={noteText}
            onChange={(e) => setNoteText(e.target.value)}
            placeholder="Add a note (optional)"
            maxLength={500}
            onKeyDown={(e) => e.key === "Enter" && addNote("yellow")}
          />
          <div className="ir-pop-row">
            {colors.map((c) => (
              <button key={c} className={`ir-swatch ir-note-${c}`} onClick={() => addNote(c)} aria-label={`Highlight ${c}`} />
            ))}
            <button className="ielts-icon-btn" onClick={() => setPending(null)} aria-label="Cancel">
              <Icon name="x" size={14} />
            </button>
          </div>
        </div>
      )}
      {openNote && notes[openNote.index] && (
        <div className="ir-note-panel" role="dialog" aria-label="Note">
          <p>
            <strong>&ldquo;{paragraphs[notes[openNote.index].para]?.text.slice(notes[openNote.index].start, notes[openNote.index].end)}&rdquo;</strong>
          </p>
          {notes[openNote.index].note ? <p>{notes[openNote.index].note}</p> : <p className="muted">No note, just a highlight.</p>}
          <div className="ir-pop-row">
            <button
              className="ielts-btn ielts-btn-small ielts-btn-light"
              onClick={() => {
                onNotesChange(notes.filter((_, j) => j !== openNote.index));
                setOpenNote(null);
              }}
            >
              <Icon name="eraser" size={14} /> Remove
            </button>
            <button className="ielts-btn ielts-btn-small" onClick={() => setOpenNote(null)}>
              Close
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

export function popStyle(x: number, y: number): React.CSSProperties {
  const w = 320;
  const left = Math.max(8, Math.min(x - w / 2, (typeof window !== "undefined" ? window.innerWidth : 1024) - w - 8));
  const top = Math.min(y + 10, (typeof window !== "undefined" ? window.innerHeight : 800) - 220);
  return { position: "fixed", left, top, width: w };
}

// ---- Dictionary popover ----

export function DictionaryPopover({
  lookup,
  sectionId,
  starred,
  onStarredChange,
  onClose,
}: {
  lookup: Lookup;
  sectionId?: number;
  starred: Set<string>;
  onStarredChange: (words: Set<string>) => void;
  onClose: () => void;
}) {
  const [data, setData] = useState<DictionaryResult | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const word = lookup.word.toLowerCase();

  useEffect(() => {
    setData(null);
    setError("");
    ieltsPublic<DictionaryResult>(`/dictionary?word=${encodeURIComponent(word)}`)
      .then(setData)
      .catch((e) => setError(e.message));
  }, [word]);

  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    document.addEventListener("keydown", esc);
    return () => document.removeEventListener("keydown", esc);
  }, [onClose]);

  const definition = data?.curated[0]?.definition ?? data?.entry.meanings[0]?.definitions[0]?.definition ?? "";
  const isStarred = starred.has(word);
  async function toggleStar() {
    setBusy(true);
    try {
      const d = isStarred
        ? await ieltsApi<{ words: { word: string }[] }>(`/starred?word=${encodeURIComponent(word)}`, { method: "DELETE" })
        : await ieltsApi<{ words: { word: string }[] }>("/starred", { method: "PUT", body: { word, definition, context: lookup.context, sectionId } });
      onStarredChange(new Set(d.words.map((w) => w.word)));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't save.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="ir-pop ir-dict" style={popStyle(lookup.x, lookup.y)} role="dialog" aria-label={`Dictionary: ${word}`} onClick={(e) => e.stopPropagation()}>
      <div className="ir-dict-head">
        <strong>{word}</strong>
        {data?.entry.phonetic && <span className="muted">{data.entry.phonetic}</span>}
        <button className="ielts-icon-btn" onClick={() => speak(word)} aria-label="Say the word">
          <Icon name="volume" size={15} />
        </button>
        <button className={`ielts-icon-btn${isStarred ? " starred" : ""}`} onClick={toggleStar} disabled={busy || !data} aria-pressed={isStarred} aria-label={isStarred ? "Unstar" : "Star this word"}>
          <Icon name="star" size={15} />
        </button>
        <button className="ielts-icon-btn" onClick={onClose} aria-label="Close">
          <Icon name="x" size={15} />
        </button>
      </div>
      {!data && !error && <p className="muted">Looking up…</p>}
      {error && <p className="ielts-error">{error}</p>}
      {data && (
        <div className="ir-dict-body">
          {data.curated.slice(0, 1).map((c) => (
            <p key={c.source} className="ir-dict-curated">
              <span className="ir-tag">In IELTS</span> {c.definition}
            </p>
          ))}
          {data.entry.meanings.slice(0, 2).map((m, i) => (
            <div key={i}>
              <em>{m.partOfSpeech}</em>
              <ol>
                {m.definitions.slice(0, 2).map((d, j) => (
                  <li key={j}>
                    {d.definition}
                    {d.example && <span className="muted"> “{d.example}”</span>}
                  </li>
                ))}
              </ol>
            </div>
          ))}
          {data.entry.notFound && data.curated.length === 0 && <p className="muted">No definition found for this word.</p>}
          {lookup.context && <p className="ir-dict-context">“{lookup.context}”</p>}
        </div>
      )}
    </div>
  );
}
