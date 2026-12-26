"use client";

import { useCallback, useEffect, useState } from "react";

type Status = { number: number; status: "waiting" | "with_staff" | "done" | "left"; ahead: number; with: string; today: boolean; reason: string; returning: boolean };
type Form = { office: string; welcome: string; reasons: string[] };

const reasonLabels: Record<string, string> = {
  counselling: "Study abroad advice",
  documents: "Bring or collect documents",
  application: "Update on my application",
  visa: "Visa help",
  classes: "IELTS / PTE classes",
  payment: "Make a payment",
  other: "Something else",
};

export default function CheckIn({ officeKey }: { officeKey: string }) {
  const store = `kansas-checkin-${officeKey}`;
  const [form, setForm] = useState<Form | null>(null);
  const [closed, setClosed] = useState("");
  const [token, setToken] = useState<string | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [f, setF] = useState({ name: "", phone: "", email: "", reason: "", note: "", consent: false, website: "" });
  const [fields, setFields] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    fetch(`/api/check-in/${encodeURIComponent(officeKey)}`, { cache: "no-store" })
      .then(async (r) => (r.ok ? setForm(await r.json()) : setClosed((await r.json().catch(() => ({}))).error ?? "Check-in isn't open.")))
      .catch(() => setClosed("We couldn't load the form. Please ask at the front desk."));
    // Back on this page later today (refresh, or the phone locked): show the same number.
    try {
      const saved = JSON.parse(localStorage.getItem(store) ?? "null");
      if (saved?.token && saved.day === new Date().toDateString()) setToken(saved.token);
    } catch {}
  }, [officeKey, store]);

  const poll = useCallback(() => {
    if (!token) return;
    fetch(`/api/check-in/status/${token}`, { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((s: Status | null) => {
        if (!s || !s.today) {
          localStorage.removeItem(store);
          setToken(null);
          setStatus(null);
        } else setStatus(s);
      })
      .catch(() => {});
  }, [token, store]);
  useEffect(() => {
    poll();
    const t = setInterval(poll, 15000);
    return () => clearInterval(t);
  }, [poll]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setFields({});
    try {
      const r = await fetch(`/api/check-in/${encodeURIComponent(officeKey)}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(f),
      });
      const d = await r.json().catch(() => ({}));
      if (r.status === 400) setFields(d.fields ?? {});
      else if (!r.ok) setFields({ form: d.error ?? "Something went wrong. Please ask at the front desk." });
      else if (d.token) {
        localStorage.setItem(store, JSON.stringify({ token: d.token, day: new Date().toDateString() }));
        setToken(d.token);
        setStatus(d.status);
      }
    } catch {
      setFields({ form: "No connection. Please try again, or ask at the front desk." });
    } finally {
      setBusy(false);
    }
  }

  function another() {
    localStorage.removeItem(store);
    setToken(null);
    setStatus(null);
    setF({ name: "", phone: "", email: "", reason: "", note: "", consent: false, website: "" });
  }

  if (token && status)
    return (
      <div className="ci-card ci-ticket" aria-live="polite">
        <p className="ci-kicker">Your number</p>
        <div className="ci-number">{status.number}</div>
        {status.status === "waiting" && (
          <>
            <h1>{status.returning ? "Welcome back!" : "Thank you, you're checked in."}</h1>
            <p className="ci-big">{status.ahead === 0 ? "You're next." : `${status.ahead} ${status.ahead === 1 ? "person is" : "people are"} ahead of you.`}</p>
            <p>Please take a seat. We&apos;ll call your number. This page updates by itself.</p>
          </>
        )}
        {status.status === "with_staff" && (
          <>
            <h1>It&apos;s your turn</h1>
            <p className="ci-big">{status.with ? `${status.with} is ready to see you.` : "Please come to the front desk."}</p>
          </>
        )}
        {(status.status === "done" || status.status === "left") && (
          <>
            <h1>Thank you for visiting</h1>
            <p>We hope we helped. Your number for today is closed.</p>
          </>
        )}
        <button className="ci-link" onClick={another}>
          Check in someone else
        </button>
      </div>
    );

  if (closed)
    return (
      <div className="ci-card">
        <h1>Check-in</h1>
        <p>{closed}</p>
      </div>
    );
  if (!form) return <div className="ci-card ci-loading">Loading…</div>;

  return (
    <form className="ci-card" onSubmit={submit} noValidate>
      <p className="ci-kicker">{form.office}</p>
      <h1>Check in</h1>
      <p>{form.welcome || "Welcome! Tell us who you are and we'll call you shortly."}</p>
      <div className="ci-field">
        <label htmlFor="ci-name">Full name</label>
        <input id="ci-name" autoComplete="name" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
        {fields.name && <span className="ci-err">{fields.name}</span>}
      </div>
      <div className="ci-field">
        <label htmlFor="ci-phone">Phone</label>
        <input id="ci-phone" type="tel" inputMode="tel" autoComplete="tel" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} />
        {fields.phone && <span className="ci-err">{fields.phone}</span>}
      </div>
      <div className="ci-field">
        <label htmlFor="ci-email">
          Email <span className="ci-opt">(optional)</span>
        </label>
        <input id="ci-email" type="email" inputMode="email" autoComplete="email" value={f.email} onChange={(e) => setF({ ...f, email: e.target.value })} />
        {fields.email && <span className="ci-err">{fields.email}</span>}
      </div>
      <fieldset className="ci-field ci-reasons">
        <legend>Why are you here today?</legend>
        {form.reasons.map((r) => (
          <label key={r} className={f.reason === r ? "on" : ""}>
            <input type="radio" name="reason" value={r} checked={f.reason === r} onChange={() => setF({ ...f, reason: r })} />
            {reasonLabels[r] ?? r}
          </label>
        ))}
        {fields.reason && <span className="ci-err">{fields.reason}</span>}
      </fieldset>
      <div className="ci-field">
        <label htmlFor="ci-note">
          Anything we should know? <span className="ci-opt">(optional)</span>
        </label>
        <input id="ci-note" maxLength={300} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} placeholder="e.g. I have an appointment with Ram" />
      </div>
      <input className="ci-hp" tabIndex={-1} autoComplete="off" aria-hidden="true" value={f.website} onChange={(e) => setF({ ...f, website: e.target.value })} />
      <label className="ci-consent">
        <input type="checkbox" checked={f.consent} onChange={(e) => setF({ ...f, consent: e.target.checked })} />
        <span>
          Kansas may keep these details to help with my visit and to contact me about it. They are only used by Kansas staff.
        </span>
      </label>
      {fields.consent && <span className="ci-err">{fields.consent}</span>}
      {fields.form && <p className="ci-err">{fields.form}</p>}
      <button className="ci-submit" disabled={busy}>
        {busy ? "Checking in…" : "Check in"}
      </button>
    </form>
  );
}
