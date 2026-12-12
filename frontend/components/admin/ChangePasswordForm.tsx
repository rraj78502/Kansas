"use client";

import { useState } from "react";
import { AdminApiError, adminApi } from "@/lib/admin";

/** The change-password form, used on My account and at a first sign-in. */
export default function ChangePasswordForm({ title = "Change password", intro, onDone }: { title?: string; intro?: React.ReactNode; onDone?: () => void }) {
  const [fields, setFields] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const d = Object.fromEntries(new FormData(form)) as Record<string, string>;
    setFields({});
    setMsg(null);
    if (d.newPassword !== d.confirm) {
      setFields({ confirm: "Passwords don't match." });
      return;
    }
    setBusy(true);
    try {
      await adminApi("/auth/password", {
        method: "POST",
        body: { currentPassword: d.currentPassword, newPassword: d.newPassword },
      });
      form.reset();
      setMsg({ ok: true, text: "Password changed. Other devices have been signed out." });
      onDone?.();
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setFields(err.fields);
      else setMsg({ ok: false, text: err instanceof Error ? err.message : "Couldn't change password." });
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="panel" style={{ maxWidth: 480 }} onSubmit={onSubmit} noValidate>
      <h2>{title}</h2>
      {intro}
      {msg && <div className={`alert ${msg.ok ? "alert-ok" : "alert-error"}`}>{msg.text}</div>}
      <div className="field">
        <label htmlFor="currentPassword">Current password</label>
        <input id="currentPassword" name="currentPassword" type="password" autoComplete="current-password" required />
        <p className="field-error">{fields.currentPassword}</p>
      </div>
      <div className="field">
        <label htmlFor="newPassword">New password</label>
        <input id="newPassword" name="newPassword" type="password" autoComplete="new-password" minLength={10} required />
        <p className="field-error">{fields.newPassword || "At least 10 characters."}</p>
      </div>
      <div className="field">
        <label htmlFor="confirm">Confirm new password</label>
        <input id="confirm" name="confirm" type="password" autoComplete="new-password" required />
        <p className="field-error">{fields.confirm}</p>
      </div>
      <button className="btn btn-primary" disabled={busy}>
        {busy ? "Saving…" : "Change password"}
      </button>
    </form>
  );
}
