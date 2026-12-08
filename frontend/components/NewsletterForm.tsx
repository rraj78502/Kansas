"use client";

import { useState } from "react";
import { ApiError, emailPattern, postJSON } from "@/lib/api";

export default function NewsletterForm() {
  const [msg, setMsg] = useState("");
  const [sending, setSending] = useState(false);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const email = String(new FormData(form).get("email") ?? "").trim();
    if (!emailPattern.test(email)) {
      setMsg("Please enter a valid email address.");
      return;
    }
    setSending(true);
    try {
      await postJSON("/newsletter", { email });
      setMsg("Thanks for subscribing!");
      form.reset();
    } catch (err) {
      setMsg(err instanceof ApiError ? err.message : "Something went wrong. Please try again.");
    } finally {
      setSending(false);
    }
  }

  return (
    <>
      <form className="newsletter" onSubmit={onSubmit} noValidate>
        <label htmlFor="newsletter-email" className="sr-only">
          Email address
        </label>
        <input id="newsletter-email" name="email" type="email" placeholder="Your email address" autoComplete="email" required />
        <button type="submit" className="btn btn-accent" disabled={sending}>
          {sending ? "…" : "Subscribe"}
        </button>
      </form>
      <p className="newsletter-msg" aria-live="polite">
        {msg}
      </p>
    </>
  );
}
