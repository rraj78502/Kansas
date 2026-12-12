"use client";

import { useState } from "react";
import { AdminApiError, adminApi } from "@/lib/admin";
import { signInWithGoogle } from "./actions";

export default function LoginForm({ googleEnabled, initialError }: { googleEnabled: boolean; initialError: string }) {
  const [error, setError] = useState(initialError);
  const [googleBusy, setGoogleBusy] = useState(false);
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
      <div className="login-card">
        <div className="brand">
          <span className="brand-mark" aria-hidden="true">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src="/logo-mark.png" alt="" width={64} height={44} />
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
        {googleEnabled && (
          <>
            <form action={signInWithGoogle} onSubmit={() => setGoogleBusy(true)}>
              <button className="btn btn-google" disabled={googleBusy}>
                <svg viewBox="0 0 48 48" width="18" height="18" aria-hidden="true">
                  <path fill="#FFC107" d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z" />
                  <path fill="#FF3D00" d="m6.3 14.7 6.6 4.8C14.7 15.1 19 12 24 12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z" />
                  <path fill="#4CAF50" d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2C29.2 35.1 26.7 36 24 36c-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z" />
                  <path fill="#1976D2" d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z" />
                </svg>
                {googleBusy ? "Opening Google…" : "Sign in with Google"}
              </button>
            </form>
            <div className="login-divider">
              <span>or use your password</span>
            </div>
          </>
        )}
        <form onSubmit={onSubmit} className="login-password">
        <div className="field">
          <label htmlFor="email">Email</label>
          <input id="email" name="email" type="email" autoComplete="username" required autoFocus={!googleEnabled} />
        </div>
        <div className="field">
          <label htmlFor="password">Password</label>
          <input id="password" name="password" type="password" autoComplete="current-password" required />
        </div>
        <button className="btn btn-primary" disabled={busy}>
          {busy ? "Signing in…" : "Sign in"}
        </button>
        </form>
      </div>
    </main>
  );
}
