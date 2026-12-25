"use client";

import { useRef, useState } from "react";
import type { FormField, PublicForm } from "@/lib/forms";
import { getTracking } from "@/lib/tracking";

type Answers = Record<string, string | string[] | boolean>;

type Props = {
  form: PublicForm;
  /** page: /f/<slug>; embed: inside another website; preview: the admin builder (never submits). */
  mode?: "page" | "embed" | "preview";
  onSubmitted?: () => void;
};

const phonePattern = /^\+?[0-9\s-]{7,16}$/;
const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function check(f: FormField, v: Answers[string] | undefined): string {
  const text = typeof v === "string" ? v.trim() : "";
  const empty = Array.isArray(v) ? v.length === 0 : typeof v === "boolean" ? !v : text === "";
  if (empty) return f.required ? (f.type === "consent" ? "Please tick this box to continue." : "This is required.") : "";
  if (f.type === "email" && !emailPattern.test(text)) return "Please enter a valid email address.";
  if (f.type === "phone" && !phonePattern.test(text)) return "Please enter a valid phone number.";
  if (f.key === "name" && text.length < 2) return "Please enter your full name.";
  return "";
}

/** Renders a lead form from its definition and sends it to the API. */
export default function LeadFormView({ form, mode = "page", onSubmitted }: Props) {
  const [answers, setAnswers] = useState<Answers>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [state, setState] = useState<"idle" | "sending" | "done">("idle");
  const [message, setMessage] = useState("");
  const honeypot = useRef<HTMLInputElement>(null);
  const id = (k: string) => `lf-${form.slug}-${k}`;

  const set = (k: string, v: Answers[string]) => {
    setAnswers((a) => ({ ...a, [k]: v }));
    if (errors[k]) setErrors((e) => ({ ...e, [k]: "" }));
  };

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (mode === "preview") return;
    const errs: Record<string, string> = {};
    for (const f of form.fields) {
      const msg = check(f, answers[f.key]);
      if (msg) errs[f.key] = msg;
    }
    setErrors(errs);
    const first = form.fields.find((f) => errs[f.key]);
    if (first) {
      document.getElementById(id(first.key))?.focus();
      return;
    }
    setState("sending");
    setMessage("");
    try {
      const res = await fetch(`/api/forms/${form.slug}/submit`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ answers, tracking: getTracking(mode === "embed" ? "embed" : "link"), website: honeypot.current?.value ?? "" }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        setErrors(data.fields ?? {});
        setMessage(data.error ?? (data.fields ? "Please check the answers marked below." : "Something went wrong. Please try again."));
        setState("idle");
        return;
      }
      setState("done");
      setMessage(data.message || form.successMessage);
      onSubmitted?.();
    } catch {
      setMessage("We couldn't reach the server. Please check your connection and try again.");
      setState("idle");
    }
  }

  if (state === "done") {
    return (
      <div className="lf-done" role="status">
        <span className="lf-done-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" strokeWidth="3">
            <path d="M20 6 9 17l-5-5" />
          </svg>
        </span>
        <p>{message}</p>
      </div>
    );
  }

  return (
    <form className={`lf lf-${mode}`} onSubmit={submit} noValidate>
      {form.fields.map((f) => {
        const err = errors[f.key];
        const describedBy = [f.help && `${id(f.key)}-help`, err && `${id(f.key)}-err`].filter(Boolean).join(" ") || undefined;
        const common = { id: id(f.key), name: f.key, "aria-invalid": err ? true : undefined, "aria-describedby": describedBy, required: f.required };
        const value = answers[f.key];
        const label = (
          <>
            {f.label}
            {f.required ? <span className="lf-req" aria-hidden="true"> *</span> : <span className="lf-opt"> (optional)</span>}
          </>
        );
        let input: React.ReactNode;
        switch (f.type) {
          case "textarea":
            input = <textarea {...common} rows={4} placeholder={f.placeholder} value={(value as string) ?? ""} onChange={(e) => set(f.key, e.target.value)} />;
            break;
          case "select":
            input = (
              <select {...common} value={(value as string) ?? ""} onChange={(e) => set(f.key, e.target.value)}>
                <option value="">Choose…</option>
                {f.options?.map((o) => (
                  <option key={o}>{o}</option>
                ))}
              </select>
            );
            break;
          case "radio":
          case "checkboxes": {
            const multi = f.type === "checkboxes";
            const list = (value as string[]) ?? [];
            return (
              <fieldset key={f.key} className="lf-field" aria-invalid={err ? true : undefined} aria-describedby={describedBy}>
                <legend>{label}</legend>
                <div className="lf-choices">
                  {f.options?.map((o, i) => (
                    <label key={o} className="lf-choice">
                      <input
                        id={i === 0 ? id(f.key) : undefined}
                        type={multi ? "checkbox" : "radio"}
                        name={f.key}
                        value={o}
                        checked={multi ? list.includes(o) : value === o}
                        onChange={(e) => set(f.key, multi ? (e.target.checked ? [...list, o] : list.filter((x) => x !== o)) : o)}
                      />
                      <span>{o}</span>
                    </label>
                  ))}
                </div>
                {f.help && <p className="lf-help" id={`${id(f.key)}-help`}>{f.help}</p>}
                {err && <p className="field-error" id={`${id(f.key)}-err`}>{err}</p>}
              </fieldset>
            );
          }
          case "consent":
            return (
              <div key={f.key} className="lf-field lf-consent">
                <label className="lf-choice">
                  <input {...common} type="checkbox" checked={value === true} onChange={(e) => set(f.key, e.target.checked)} />
                  <span>{label}</span>
                </label>
                {f.help && <p className="lf-help" id={`${id(f.key)}-help`}>{f.help}</p>}
                {err && <p className="field-error" id={`${id(f.key)}-err`}>{err}</p>}
              </div>
            );
          default: {
            const type = f.type === "phone" ? "tel" : f.type === "text" ? "text" : f.type;
            const auto = { name: "name", email: "email", phone: "tel" }[f.key];
            input = (
              <input
                {...common}
                type={type}
                inputMode={f.type === "phone" ? "tel" : f.type === "number" ? "decimal" : undefined}
                autoComplete={auto}
                placeholder={f.placeholder}
                value={(value as string) ?? ""}
                onChange={(e) => set(f.key, e.target.value)}
              />
            );
          }
        }
        return (
          <div key={f.key} className="lf-field">
            <label htmlFor={id(f.key)}>{label}</label>
            {input}
            {f.help && <p className="lf-help" id={`${id(f.key)}-help`}>{f.help}</p>}
            {err && <p className="field-error" id={`${id(f.key)}-err`}>{err}</p>}
          </div>
        );
      })}
      <input ref={honeypot} className="hp" type="text" name="website" tabIndex={-1} autoComplete="off" aria-hidden="true" />
      {message && (
        <p className="form-error" role="alert">
          {message}
        </p>
      )}
      <button type="submit" className="btn btn-primary btn-lg lf-submit" disabled={state === "sending" || mode === "preview"}>
        {state === "sending" ? "Sending…" : form.submitLabel}
      </button>
      {mode === "preview" && <p className="lf-help">Preview: the button works on the real form.</p>}
    </form>
  );
}
