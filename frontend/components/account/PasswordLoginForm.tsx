"use client";

import Link from "next/link";
import { useState } from "react";
import { studentApi, StudentApiError } from "@/lib/student";

/** canReset: show "Forgot password?", which needs outgoing email. */
export default function PasswordLoginForm({ next, canReset = true }: { next: string; canReset?: boolean }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setInfo("");
    try {
      await studentApi("/login", { method: "POST", body: { email, password }, quiet: true });
      window.location.assign(next);
    } catch (err) {
      if (err instanceof StudentApiError && err.data.unverified) setInfo(err.message);
      else setError(err instanceof Error ? err.message : "Couldn't sign in.");
      setBusy(false);
    }
  }

  return (
    <form className="auth-form" onSubmit={submit}>
      <label>
        Email
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
      </label>
      <label>
        <span className="label-row">
          Password {canReset && <Link href="/account/forgot">Forgot password?</Link>}
        </span>
        <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
      </label>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {info && (
        <p className="form-info" role="status">
          {info}
        </p>
      )}
      <button className="btn btn-primary" disabled={busy}>
        {busy ? "Signing in…" : "Sign in"}
      </button>
    </form>
  );
}
