"use client";

import Link from "next/link";
import { useState } from "react";
import { normalizePhone, phoneError, studentApi, StudentApiError } from "@/lib/student";
import PhoneField from "./PhoneField";

export default function SignupForm({ next }: { next: string }) {
  const [form, setForm] = useState({ name: "", email: "", phone: "", password: "" });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [sentTo, setSentTo] = useState("");
  const [show, setShow] = useState(false);

  const set = (k: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement>) => setForm({ ...form, [k]: e.target.value });

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const local: Record<string, string> = {};
    if (form.name.trim().length < 2) local.name = "Enter your full name.";
    if (!normalizePhone(form.phone)) local.phone = phoneError;
    if (form.password.length < 10) local.password = "Password must be at least 10 characters.";
    setErrors(local);
    if (Object.keys(local).length) return;
    setBusy(true);
    setError("");
    try {
      const d = await studentApi<{ email: string }>("/signup", { method: "POST", body: { ...form, phone: normalizePhone(form.phone) }, quiet: true });
      sessionStorage.setItem("kansas-next", next);
      setSentTo(d.email);
    } catch (err) {
      if (err instanceof StudentApiError) {
        setErrors(err.fields);
        if (!Object.keys(err.fields).length) setError(err.message);
      } else setError("Couldn't create your account. Please try again.");
    } finally {
      setBusy(false);
    }
  }

  if (sentTo) {
    return (
      <div className="auth-done" role="status">
        <h3>Check your email</h3>
        <p>
          We&apos;ve sent a link to <strong>{sentTo}</strong>. Open it to confirm your email and finish creating your account.
        </p>
        <p className="muted-text">Can&apos;t find it? Check your spam folder. The link works for 48 hours.</p>
      </div>
    );
  }

  return (
    <form className="auth-form" onSubmit={submit} noValidate>
      <label>
        Full name
        <input value={form.name} onChange={set("name")} autoComplete="name" aria-invalid={!!errors.name} maxLength={120} required />
        {errors.name && <span className="field-error">{errors.name}</span>}
      </label>
      <label>
        Email
        <input type="email" value={form.email} onChange={set("email")} autoComplete="email" aria-invalid={!!errors.email} required />
        {errors.email && <span className="field-error">{errors.email}</span>}
      </label>
      <PhoneField value={form.phone} onChange={(phone) => setForm({ ...form, phone })} error={errors.phone} onError={(m) => setErrors({ ...errors, phone: m })} />
      <label>
        Password
        <span className="password-wrap">
          <input
            type={show ? "text" : "password"}
            value={form.password}
            onChange={set("password")}
            autoComplete="new-password"
            aria-invalid={!!errors.password}
            minLength={10}
            maxLength={72}
            required
          />
          <button type="button" className="link-btn" onClick={() => setShow((s) => !s)} aria-pressed={show}>
            {show ? "Hide" : "Show"}
          </button>
        </span>
        <small>At least 10 characters.</small>
        {errors.password && <span className="field-error">{errors.password}</span>}
      </label>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <button className="btn btn-primary" disabled={busy}>
        {busy ? "Creating account…" : "Create account"}
      </button>
      <p className="small-print">
        By creating an account you agree that our counsellors may contact you about your study plans. <Link href="/contact">Questions?</Link>
      </p>
    </form>
  );
}
