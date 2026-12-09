"use client";

import { useState } from "react";
import { AdminApiError, adminApi } from "@/lib/admin";

export default function LoginPage() {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>;
    setBusy(true);
    setError("");
    try {
      await adminApi("/auth/login", { method: "POST", body: { email: data.email, password: data.password } });
      const next = new URLSearchParams(window.location.search).get("next");
      // Only follow same-site admin paths.
      window.location.assign(next && next.startsWith("/admin") && !next.startsWith("//") ? next : "/admin");
    } catch (err) {
      setError(err instanceof AdminApiError ? err.message : "Login failed.");
      setBusy(false);
    }
  }

  return (
    <main className="login-page">
      <form className="login-card" onSubmit={onSubmit}>
        <div className="brand">
          <span className="brand-mark" aria-hidden="true">
            K
          </span>
          <span className="brand-text">
            <strong>KANSAS</strong>
            <small>Admin panel</small>
          </span>
        </div>
        <h1>Sign in</h1>
        <p>Manage enquiries, subscribers and staff accounts.</p>
        {error && (
          <div className="alert alert-error" role="alert">
            {error}
          </div>
        )}
        <div className="field">
          <label htmlFor="email">Email</label>
          <input id="email" name="email" type="email" autoComplete="username" required autoFocus />
        </div>
        <div className="field">
          <label htmlFor="password">Password</label>
          <input id="password" name="password" type="password" autoComplete="current-password" required />
        </div>
        <button className="btn btn-primary" disabled={busy}>
          {busy ? "Signing in…" : "Sign in"}
        </button>
      </form>
    </main>
  );
}
