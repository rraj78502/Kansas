"use client";

import { useEffect, useRef, useState } from "react";
import { AdminApiError, adminApi } from "@/lib/admin";

type Props = {
  /** Admin API path that takes {password}, e.g. /users/3/password. */
  path: string;
  name: string;
  email: string;
  /** Extra line under the title, e.g. what happens to a Google account. */
  note?: string;
  onClose: () => void;
};

// No look-alike characters (0/O, 1/l/I), so it can be read out or typed from a note.
const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789";

function generate(length = 14): string {
  const bytes = new Uint32Array(length);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => alphabet[b % alphabet.length]).join("");
}

/** Lets an admin set a new password for someone else's account. */
export default function SetPasswordDialog({ path, name, email, note, onClose }: Props) {
  const [password, setPassword] = useState("");
  const [show, setShow] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [copied, setCopied] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    inputRef.current?.focus();
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && !busy && onClose();
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [busy, onClose]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    if (password.length < 10) {
      setError("Password must be at least 10 characters.");
      return;
    }
    setBusy(true);
    try {
      await adminApi(path, { method: "POST", body: { password } });
      setDone(true);
    } catch (err) {
      setError(err instanceof AdminApiError ? err.fields.password || err.message : "Couldn't set the password.");
    } finally {
      setBusy(false);
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(password);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setShow(true);
    }
  }

  return (
    <div className="modal-backdrop" onClick={() => !busy && onClose()}>
      <div className="modal" role="dialog" aria-modal="true" aria-labelledby="setpw-title" onClick={(e) => e.stopPropagation()}>
        <h2 id="setpw-title">Set a new password</h2>
        <p className="muted">
          For <strong>{name || email}</strong>
          {name && <> ({email})</>}.
          {note && <> {note}</>}
        </p>
        {done ? (
          <>
            <div className="alert alert-ok">
              Password changed. They&apos;ve been signed out everywhere and can now sign in with {email} and the new password.
            </div>
            <p className="muted">Share the password privately, for example by phone, and ask them to change it after signing in.</p>
            <div className="setpw-row">
              <code className="setpw-show">{show ? password : "•".repeat(password.length)}</code>
              <button type="button" className="btn btn-light btn-sm" onClick={() => setShow(!show)}>
                {show ? "Hide" : "Show"}
              </button>
              <button type="button" className="btn btn-light btn-sm" onClick={copy}>
                {copied ? "Copied" : "Copy"}
              </button>
            </div>
            <div className="modal-actions">
              <button className="btn btn-primary" onClick={onClose}>
                Done
              </button>
            </div>
          </>
        ) : (
          <form onSubmit={save} noValidate>
            <div className="field">
              <label htmlFor="setpw-input">New password</label>
              <div className="setpw-row">
                <input
                  ref={inputRef}
                  id="setpw-input"
                  type={show ? "text" : "password"}
                  autoComplete="new-password"
                  value={password}
                  onChange={(e) => {
                    setPassword(e.target.value);
                    setError("");
                  }}
                  minLength={10}
                  maxLength={72}
                  required
                  aria-invalid={!!error}
                  aria-describedby="setpw-help"
                />
                <button type="button" className="btn btn-light btn-sm" onClick={() => setShow(!show)}>
                  {show ? "Hide" : "Show"}
                </button>
                <button
                  type="button"
                  className="btn btn-light btn-sm"
                  onClick={() => {
                    setPassword(generate());
                    setShow(true);
                    setError("");
                  }}
                >
                  Generate
                </button>
              </div>
              <p id="setpw-help" className={error ? "field-error" : "hint"} role={error ? "alert" : undefined}>
                {error || "At least 10 characters. They'll be signed out on every device."}
              </p>
            </div>
            <div className="modal-actions">
              <button type="button" className="btn btn-light" onClick={onClose} disabled={busy}>
                Cancel
              </button>
              <button className="btn btn-primary" disabled={busy}>
                {busy ? "Saving…" : "Set password"}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}
