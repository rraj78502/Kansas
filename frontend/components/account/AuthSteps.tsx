"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { normalizePhone, phoneError, safeNextPath, studentApi, StudentApiError, type StudentAccount } from "@/lib/student";
import PhoneField from "./PhoneField";

/** /account/verify?token=… — confirms the email address and signs the student in. */
export function VerifyEmail() {
  const token = useSearchParams().get("token") ?? "";
  const [error, setError] = useState("");
  const ran = useRef(false);
  useEffect(() => {
    if (ran.current) return;
    ran.current = true;
    studentApi("/verify", { method: "POST", body: { token }, quiet: true })
      .then(() => {
        const next = safeNextPath(sessionStorage.getItem("kansas-next"));
        sessionStorage.removeItem("kansas-next");
        window.location.replace(next);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "This link didn't work."));
  }, [token]);
  if (!error)
    return (
      <p className="muted-text">
        <span className="spinner" /> Confirming your email…
      </p>
    );
  return (
    <>
      <p className="form-error" role="alert">
        {error}
      </p>
      <Link className="btn btn-primary" href="/account/login">
        Go to sign in
      </Link>
    </>
  );
}

/** /account/forgot */
export function ForgotPassword() {
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await studentApi("/forgot", { method: "POST", body: { email }, quiet: true });
      setSent(email);
    } catch (err) {
      setError(err instanceof StudentApiError ? (err.fields.email ?? err.message) : "Something went wrong.");
    } finally {
      setBusy(false);
    }
  }
  if (sent)
    return (
      <div className="auth-done" role="status">
        <p>
          If there&apos;s an account for <strong>{sent}</strong>, we&apos;ve emailed it a link to choose a new password. The link works for 1 hour.
        </p>
        <Link href="/account/login">Back to sign in</Link>
      </div>
    );
  return (
    <form className="auth-form" onSubmit={submit}>
      <label>
        Email
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required autoFocus />
      </label>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <button className="btn btn-primary" disabled={busy}>
        {busy ? "Sending…" : "Email me a reset link"}
      </button>
      <p className="auth-switch">
        Signed up with Google? <Link href="/account/login">Use “Continue with Google”</Link> instead.
      </p>
    </form>
  );
}

/** /account/reset?token=… */
export function ResetPassword() {
  const token = useSearchParams().get("token") ?? "";
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (password.length < 10) {
      setError("Password must be at least 10 characters.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await studentApi("/reset", { method: "POST", body: { token, password }, quiet: true });
      window.location.replace("/account");
    } catch (err) {
      setError(err instanceof StudentApiError ? (err.fields.password ?? err.message) : "Something went wrong.");
      setBusy(false);
    }
  }
  return (
    <form className="auth-form" onSubmit={submit}>
      <label>
        New password
        <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" minLength={10} maxLength={72} required autoFocus />
        <small>At least 10 characters. You&apos;ll be signed out on other devices.</small>
      </label>
      {error && (
        <p className="form-error" role="alert">
          {error} {error.includes("expired") && <Link href="/account/forgot">Get a new link</Link>}
        </p>
      )}
      <button className="btn btn-primary" disabled={busy}>
        {busy ? "Saving…" : "Save new password"}
      </button>
    </form>
  );
}

/** /account/complete — students who signed up with Google add their mobile number. */
export function CompleteProfile() {
  const next = safeNextPath(useSearchParams().get("next"));
  const [student, setStudent] = useState<StudentAccount | null>(null);
  const [phone, setPhone] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    studentApi<{ student: StudentAccount }>("/me")
      .then((d) => {
        if (d.student.phone) window.location.replace(next);
        else setStudent(d.student);
      })
      .catch(() => {});
  }, [next]);
  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const normal = normalizePhone(phone);
    if (!normal) {
      setError(phoneError);
      return;
    }
    setBusy(true);
    try {
      await studentApi("/phone", { method: "PUT", body: { phone: normal } });
      window.location.replace(next);
    } catch (err) {
      setError(err instanceof StudentApiError ? (err.fields.phone ?? err.message) : "Couldn't save your number.");
      setBusy(false);
    }
  }
  if (!student)
    return (
      <p className="muted-text">
        <span className="spinner" /> Loading…
      </p>
    );
  return (
    <form className="auth-form" onSubmit={submit} noValidate>
      <p>
        Welcome{student.name ? `, ${student.name.split(" ")[0]}` : ""}! Add your mobile number so a counsellor can reach you about your plans.
      </p>
      <PhoneField value={phone} onChange={setPhone} error={error} onError={setError} autoFocus />
      <button className="btn btn-primary" disabled={busy}>
        {busy ? "Saving…" : "Continue"}
      </button>
    </form>
  );
}
