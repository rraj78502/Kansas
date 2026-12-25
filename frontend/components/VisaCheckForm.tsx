"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import Icon from "./Icon";
import { normalizePhone, phoneError } from "@/lib/student";
import { vcOptions } from "@/lib/visaCheck";
import { getTracking } from "@/lib/tracking";

type Form = {
  name: string;
  email: string;
  phone: string;
  dateOfBirth: string;
  qualification: string;
  grade: string;
  englishTest: string;
  englishScore: string;
  country: string;
  level: string;
  budget: string;
  refused: string;
  refusalNote: string;
  intake: string;
  heardFrom: string;
};

const empty: Form = {
  name: "",
  email: "",
  phone: "",
  dateOfBirth: "",
  qualification: "",
  grade: "",
  englishTest: "",
  englishScore: "",
  country: "",
  level: "",
  budget: "",
  refused: "",
  refusalNote: "",
  intake: "",
  heardFrom: "",
};

const steps = [
  { title: "Personal info", fields: ["name", "email", "phone", "dateOfBirth"] },
  { title: "Education", fields: ["qualification", "grade", "englishTest", "englishScore"] },
  { title: "Preferences", fields: ["country", "level", "budget"] },
  { title: "A few more", fields: ["refused", "refusalNote", "intake", "heardFrom"] },
] as const;

const STORE_KEY = "kansas-visa-check";

function check(step: number, f: Form): Record<string, string> {
  const e: Record<string, string> = {};
  if (step === 0) {
    if (f.name.trim().length < 2) e.name = "Please enter your full name.";
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(f.email.trim())) e.email = "Please enter a valid email address.";
    if (!normalizePhone(f.phone)) e.phone = phoneError;
    const dob = new Date(f.dateOfBirth);
    const age = (Date.now() - dob.getTime()) / (365.25 * 86_400_000);
    if (!f.dateOfBirth || Number.isNaN(age)) e.dateOfBirth = "Enter your date of birth.";
    else if (age < 14 || age > 70) e.dateOfBirth = "Check your date of birth.";
  }
  if (step === 1) {
    if (!f.qualification) e.qualification = "Choose your highest qualification.";
    if (!f.grade.trim()) e.grade = "Enter your GPA or percentage, e.g. 3.2 or 72%.";
    if (!f.englishTest) e.englishTest = "Choose an option.";
    if (f.englishTest && f.englishTest !== "none" && !f.englishScore.trim()) e.englishScore = "Enter your overall score.";
  }
  if (step === 2) {
    if (!f.country) e.country = "Choose a country.";
    if (!f.level) e.level = "Choose a course level.";
    if (!f.budget) e.budget = "Choose a budget range.";
  }
  if (step === 3) {
    if (!f.refused) e.refused = "Please answer yes or no.";
    if (!f.intake) e.intake = "Choose when you plan to go.";
    if (!f.heardFrom) e.heardFrom = "Choose an option.";
  }
  return e;
}

export default function VisaCheckForm({ whatsapp }: { whatsapp: string }) {
  const [step, setStep] = useState(0);
  const [form, setForm] = useState<Form>(empty);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState<string | null>(null);
  const top = useRef<HTMLDivElement>(null);
  const honeypot = useRef<HTMLInputElement>(null);

  // Keep answers if the page is reloaded.
  useEffect(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(STORE_KEY) || "null");
      if (saved?.form) {
        setForm({ ...empty, ...saved.form });
        setStep(Math.min(Number(saved.step) || 0, 3));
      }
    } catch {}
  }, []);
  useEffect(() => {
    if (done) return;
    try {
      sessionStorage.setItem(STORE_KEY, JSON.stringify({ form, step }));
    } catch {}
  }, [form, step, done]);

  const set = (k: keyof Form) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
    setForm((f) => ({ ...f, [k]: e.target.value }));
    if (errors[k]) setErrors(({ [k]: _, ...rest }) => rest);
  };

  function go(to: number) {
    setStep(to);
    setError("");
    requestAnimationFrame(() => {
      top.current?.scrollIntoView({ behavior: "smooth", block: "start" });
      top.current?.querySelector<HTMLElement>("input, select, textarea")?.focus({ preventScroll: true });
    });
  }

  async function next(e: React.FormEvent) {
    e.preventDefault();
    const errs = check(step, form);
    setErrors(errs);
    if (Object.keys(errs).length) {
      top.current?.querySelector<HTMLElement>(`[name="${Object.keys(errs)[0]}"]`)?.focus();
      return;
    }
    if (step < 3) return go(step + 1);
    setBusy(true);
    setError("");
    try {
      const res = await fetch("/api/visa-check", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...form, phone: normalizePhone(form.phone), website: honeypot.current?.value ?? "", tracking: getTracking("website") }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        const fields: Record<string, string> = data.fields ?? {};
        if (Object.keys(fields).length) {
          setErrors(fields);
          const first = steps.findIndex((s) => s.fields.some((f) => fields[f]));
          if (first >= 0 && first !== step) go(first);
        }
        throw new Error(data.error ?? "Please check the highlighted answers.");
      }
      try {
        sessionStorage.removeItem(STORE_KEY);
        localStorage.setItem("kansas-lead-done", String(Date.now()));
      } catch {}
      setDone(form.name.trim().split(/\s+/)[0]);
      requestAnimationFrame(() => top.current?.scrollIntoView({ behavior: "smooth", block: "start" }));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't send. Please try again.");
    } finally {
      setBusy(false);
    }
  }

  if (done !== null) {
    return (
      <div className="vc-card vc-done" ref={top} role="status">
        <div className="vc-done-icon">
          <Icon name="check" size={34} />
        </div>
        <h2>Thank you{done ? `, ${done}` : ""}!</h2>
        <p className="lead">Our counsellor will contact you within 24 hours.</p>
        <p>We&apos;ll look at your education, English score and plans and tell you which countries, courses and intakes suit you best.</p>
        <div className="vc-done-actions">
          {whatsapp && (
            <a className="btn btn-primary" href={`https://wa.me/${whatsapp}`} target="_blank" rel="noopener noreferrer">
              Chat on WhatsApp now
            </a>
          )}
          <Link className="btn btn-ghost" href="/tools/funding-calculator">
            Work out the funds you need
          </Link>
          <Link className="btn btn-ghost" href="/blog">
            Read our study abroad blog
          </Link>
        </div>
      </div>
    );
  }

  const field = (k: keyof Form, label: string, input: React.ReactNode, hint?: string) => (
    <div className={`vc-field${errors[k] ? " has-error" : ""}`}>
      <label htmlFor={`vc-${k}`}>{label}</label>
      {input}
      {errors[k] ? (
        <span className="field-error" id={`vc-${k}-err`}>
          {errors[k]}
        </span>
      ) : (
        hint && <small>{hint}</small>
      )}
    </div>
  );
  const attrs = (k: keyof Form) => ({
    id: `vc-${k}`,
    name: k,
    value: form[k],
    onChange: set(k),
    "aria-invalid": !!errors[k],
    "aria-describedby": errors[k] ? `vc-${k}-err` : undefined,
  });
  const select = (k: keyof typeof vcOptions & keyof Form, placeholder = "Choose…") => (
    <select {...attrs(k)}>
      <option value="">{placeholder}</option>
      {vcOptions[k].map(([v, l]) => (
        <option key={v} value={v}>
          {l}
        </option>
      ))}
    </select>
  );
  const choices = (k: "country" | "level" | "refused", opts: readonly (readonly [string, string])[]) => (
    <div className="vc-choices" role="radiogroup" aria-labelledby={`vc-${k}-label`} aria-invalid={!!errors[k]}>
      {opts.map(([v, l]) => (
        <label key={v} className={`vc-choice${form[k] === v ? " on" : ""}`}>
          <input type="radio" name={k} value={v} checked={form[k] === v} onChange={set(k)} />
          {l}
        </label>
      ))}
    </div>
  );
  const group = (k: "country" | "level" | "refused", label: string, opts: readonly (readonly [string, string])[]) => (
    <div className={`vc-field${errors[k] ? " has-error" : ""}`}>
      <span className="vc-label" id={`vc-${k}-label`}>
        {label}
      </span>
      {choices(k, opts)}
      {errors[k] && <span className="field-error">{errors[k]}</span>}
    </div>
  );

  const pct = Math.round(((step + 1) / steps.length) * 100);

  return (
    <form className="vc-card" onSubmit={next} noValidate ref={top as unknown as React.RefObject<HTMLFormElement>}>
      <div className="vc-progress" aria-hidden="true">
        <div className="vc-progress-bar" style={{ width: `${pct}%` }} />
      </div>
      <ol className="vc-steps">
        {steps.map((s, i) => (
          <li key={s.title} className={i === step ? "current" : i < step ? "past" : ""} aria-current={i === step ? "step" : undefined}>
            <span className="vc-step-num">{i < step ? <Icon name="check" size={14} /> : i + 1}</span>
            <span className="vc-step-title">{s.title}</span>
          </li>
        ))}
      </ol>
      <p className="vc-step-count">
        Step {step + 1} of {steps.length}: <strong>{steps[step].title}</strong>
      </p>

      {step === 0 && (
        <div className="vc-grid">
          {field("name", "Full name", <input {...attrs("name")} autoComplete="name" maxLength={120} />)}
          {field("email", "Email", <input {...attrs("email")} type="email" autoComplete="email" />)}
          {field(
            "phone",
            "Mobile number",
            <div className="phone-group">
              {!form.phone.trim().startsWith("+") && <span className="phone-prefix">+977</span>}
              <input {...attrs("phone")} type="tel" inputMode="tel" autoComplete="tel" placeholder="98XXXXXXXX" maxLength={24} />
            </div>,
            "Outside Nepal? Start with + and your country code.",
          )}
          {field("dateOfBirth", "Date of birth", <input {...attrs("dateOfBirth")} type="date" autoComplete="bday" max={new Date().toISOString().slice(0, 10)} />)}
        </div>
      )}

      {step === 1 && (
        <div className="vc-grid">
          {field("qualification", "Highest qualification", select("qualification"))}
          {field("grade", "GPA or percentage", <input {...attrs("grade")} placeholder="e.g. 3.2 GPA or 72%" maxLength={30} />)}
          {field("englishTest", "IELTS / PTE or other English test", select("englishTest"))}
          {form.englishTest && form.englishTest !== "none" &&
            field("englishScore", "Overall score", <input {...attrs("englishScore")} placeholder="e.g. 6.5" maxLength={20} inputMode="decimal" />)}
        </div>
      )}

      {step === 2 && (
        <>
          {group("country", "Preferred country", vcOptions.country)}
          {group("level", "Preferred course level", vcOptions.level)}
          <div className="vc-grid">
            {field("budget", "Budget for the first year (tuition and living)", select("budget"))}
          </div>
        </>
      )}

      {step === 3 && (
        <>
          {group("refused", "Have you ever been refused a visa?", [
            ["no", "No"],
            ["yes", "Yes"],
          ])}
          {form.refused === "yes" &&
            field(
              "refusalNote",
              "Which country and when? (optional)",
              <textarea {...attrs("refusalNote")} rows={2} maxLength={500} />,
              "A refusal doesn't rule you out, but it changes how we prepare your file.",
            )}
          <div className="vc-grid">
            {field("intake", "When do you plan to go?", select("intake"))}
            {field("heardFrom", "How did you hear about us?", select("heardFrom"))}
          </div>
        </>
      )}

      <input ref={honeypot} type="text" name="website" tabIndex={-1} autoComplete="off" className="hp" aria-hidden="true" />
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div className="vc-nav">
        {step > 0 ? (
          <button type="button" className="btn btn-ghost" onClick={() => go(step - 1)}>
            Back
          </button>
        ) : (
          <span />
        )}
        <button className="btn btn-primary" disabled={busy}>
          {step < 3 ? "Next" : busy ? "Sending…" : "Get my free assessment"}
          {step < 3 && <Icon name="arrow" size={16} />}
        </button>
      </div>
      <p className="vc-fine">Free and no obligation. We only use your details to advise you about studying abroad and never share them.</p>
    </form>
  );
}
