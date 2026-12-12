"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import { AdminApiError, adminApi } from "@/lib/admin";
import { type BookKind, kindLabel, type LibraryBook, partCount, skills } from "@/lib/ielts";

type BookDraft = { id?: number; kind: BookKind; number: string; title: string; year: string; published: boolean };
type TestDraft = { id?: number; bookId: number; number: string; title: string };
const total = Object.values(partCount).reduce((a, b) => a + b, 0);

export default function IeltsAdminPage() {
  const [books, setBooks] = useState<LibraryBook[] | null>(null);
  const [error, setError] = useState("");
  const [book, setBook] = useState<BookDraft | null>(null);
  const [test, setTest] = useState<TestDraft | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [deleting, setDeleting] = useState<{ kind: "book" | "test"; id: number; name: string } | null>(null);

  const load = () =>
    adminApi<{ books: LibraryBook[] }>("/ielts")
      .then((d) => setBooks(d.books))
      .catch((e) => setError(e.message));
  useEffect(() => {
    load();
  }, []);

  async function run(fn: () => Promise<unknown>, done: () => void) {
    setBusy(true);
    setErrors({});
    setError("");
    try {
      await fn();
      done();
      await load();
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setErrors(err.fields);
      else setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setBusy(false);
    }
  }

  function saveBook(e: React.FormEvent) {
    e.preventDefault();
    if (!book) return;
    const body = { kind: book.kind, number: Number(book.number), title: book.title, year: book.year ? Number(book.year) : null, published: book.published };
    run(() => adminApi(book.id ? `/ielts/books/${book.id}` : "/ielts/books", { method: book.id ? "PUT" : "POST", body }), () => setBook(null));
  }
  function saveTest(e: React.FormEvent) {
    e.preventDefault();
    if (!test) return;
    const body = { bookId: test.bookId, number: Number(test.number), title: test.title };
    run(() => adminApi(test.id ? `/ielts/tests/${test.id}` : "/ielts/tests", { method: test.id ? "PUT" : "POST", body }), () => setTest(null));
  }
  function remove() {
    if (!deleting) return;
    run(() => adminApi(`/ielts/${deleting.kind}s/${deleting.id}`, { method: "DELETE" }), () => setDeleting(null));
  }

  const sorted = (books ?? []).slice().sort((a, b) => (a.kind === b.kind ? b.number - a.number : a.kind.localeCompare(b.kind)));

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>IELTS tests</h1>
          <p>Practice books and tests for /ielts. A book appears to students once it is published and has at least one published section.</p>
        </div>
        <button className="btn btn-primary" onClick={() => { setErrors({}); setBook({ kind: "academic", number: "", title: "", year: String(new Date().getFullYear()), published: false }); }}>
          Add book
        </button>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      {book && (
        <form className="panel" onSubmit={saveBook} noValidate>
          <h2>{book.id ? "Edit book" : "New book"}</h2>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="bk">Type</label>
              <select id="bk" value={book.kind} onChange={(e) => setBook({ ...book, kind: e.target.value as BookKind })}>
                <option value="academic">Academic</option>
                <option value="general">General Training</option>
              </select>
              {errors.kind && <p className="field-error">{errors.kind}</p>}
            </div>
            <div className="field">
              <label htmlFor="bn">Number</label>
              <input id="bn" inputMode="numeric" value={book.number} onChange={(e) => setBook({ ...book, number: e.target.value })} aria-invalid={!!errors.number} />
              {errors.number && <p className="field-error">{errors.number}</p>}
            </div>
            <div className="field">
              <label htmlFor="bt">Title</label>
              <input id="bt" value={book.title} onChange={(e) => setBook({ ...book, title: e.target.value })} placeholder="Kansas IELTS Academic 1" aria-invalid={!!errors.title} maxLength={120} />
              {errors.title && <p className="field-error">{errors.title}</p>}
            </div>
            <div className="field">
              <label htmlFor="by">Year</label>
              <input id="by" inputMode="numeric" value={book.year} onChange={(e) => setBook({ ...book, year: e.target.value })} aria-invalid={!!errors.year} />
              {errors.year && <p className="field-error">{errors.year}</p>}
            </div>
          </div>
          <label className="toggle">
            <input type="checkbox" checked={book.published} onChange={(e) => setBook({ ...book, published: e.target.checked })} /> Published (visible to students)
          </label>
          <div className="save-bar">
            <button className="btn btn-primary" disabled={busy}>{busy ? "Saving…" : "Save book"}</button>
            <button type="button" className="btn btn-light" onClick={() => setBook(null)}>Cancel</button>
          </div>
        </form>
      )}

      {test && (
        <form className="panel" onSubmit={saveTest} noValidate>
          <h2>{test.id ? "Edit test" : "New test"}</h2>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="tn">Test number</label>
              <input id="tn" inputMode="numeric" value={test.number} onChange={(e) => setTest({ ...test, number: e.target.value })} aria-invalid={!!errors.number} />
              {errors.number && <p className="field-error">{errors.number}</p>}
            </div>
            <div className="field">
              <label htmlFor="tt">Title (optional)</label>
              <input id="tt" value={test.title} onChange={(e) => setTest({ ...test, title: e.target.value })} placeholder="Test 1" maxLength={120} />
            </div>
          </div>
          <div className="save-bar">
            <button className="btn btn-primary" disabled={busy}>{busy ? "Saving…" : "Save test"}</button>
            <button type="button" className="btn btn-light" onClick={() => setTest(null)}>Cancel</button>
          </div>
        </form>
      )}

      {!books ? (
        <div className="loading">Loading…</div>
      ) : sorted.length === 0 ? (
        <div className="panel empty">No books yet. Add a book, then add tests to it.</div>
      ) : (
        sorted.map((b) => (
          <section key={b.id} className="panel">
            <div className="panel-head">
              <h2>
                {b.title} <span className="tag">{kindLabel(b.kind)} {b.number}</span>{" "}
                {b.published ? <span className="pill-ok">Published</span> : <span className="pill-warn">Hidden</span>}
              </h2>
              <div className="row-actions">
                <button className="link-btn" onClick={() => { setErrors({}); setTest({ bookId: b.id, number: String((b.tests.reduce((m, t) => Math.max(m, t.number), 0) || 0) + 1), title: "" }); }}>Add test</button>
                <button className="link-btn" onClick={() => { setErrors({}); setBook({ id: b.id, kind: b.kind, number: String(b.number), title: b.title, year: b.year ? String(b.year) : "", published: b.published }); window.scrollTo({ top: 0, behavior: "smooth" }); }}>Edit</button>
                <button className="link-btn danger" onClick={() => setDeleting({ kind: "book", id: b.id, name: b.title })}>Delete</button>
              </div>
            </div>
            {b.tests.length === 0 ? (
              <p className="muted">No tests in this book yet.</p>
            ) : (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Test</th>
                      {skills.map((s) => (
                        <th key={s}>{s[0].toUpperCase() + s.slice(1)}</th>
                      ))}
                      <th>Published</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {b.tests.slice().sort((x, y) => x.number - y.number).map((t) => (
                      <tr key={t.id}>
                        <td>
                          <Link href={`/admin/ielts/${t.id}`}><strong>Test {t.number}</strong></Link>
                          {t.title && t.title !== `Test ${t.number}` && <span className="sub"> {t.title}</span>}
                        </td>
                        {skills.map((s) => {
                          const n = t.sections.filter((x) => x.skill === s).length;
                          return <td key={s}>{n} / {partCount[s]}</td>;
                        })}
                        <td>{t.sections.filter((x) => x.published).length} / {total}</td>
                        <td className="row-actions">
                          <Link className="link-btn" href={`/admin/ielts/${t.id}`}>Edit content</Link>
                          <button className="link-btn" onClick={() => { setErrors({}); setTest({ id: t.id, bookId: b.id, number: String(t.number), title: t.title }); window.scrollTo({ top: 0, behavior: "smooth" }); }}>Rename</button>
                          <button className="link-btn danger" onClick={() => setDeleting({ kind: "test", id: t.id, name: `Test ${t.number}` })}>Delete</button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        ))
      )}

      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting.name}?`}
          message={deleting.kind === "book" ? "Every test in this book, and students' answers and feedback for them, are deleted too." : "Every section of this test, and students' answers and feedback for it, are deleted too."}
          busy={busy}
          onConfirm={remove}
          onCancel={() => setDeleting(null)}
        />
      )}
    </>
  );
}
