"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import Icon from "./Icon";
import { normalizePhone, phoneError } from "@/lib/student";
import { CONSENT_EVENT, consentPending } from "@/lib/consent";
import { getTracking } from "@/lib/tracking";

const SHOWN_KEY = "kansas-lead-popup"; // when it was last shown
const DONE_KEY = "kansas-lead-done"; // set once someone sends their details
const DELAY_MS = 30_000;
const QUIET_DAYS = 7;
// Pages where a popup would get in the way of a form or a signed-in task.
const skip = /^\/(contact|visa-check|account|counsellor)(\/|$)/;

function due() {
  try {
    if (localStorage.getItem(DONE_KEY)) return false;
    const last = Number(localStorage.getItem(SHOWN_KEY) || 0);
    return Date.now() - last > QUIET_DAYS * 86_400_000;
  } catch {
    return false;
  }
}

/** "Free visa eligibility assessment" card, shown once after 30 seconds, then not again for 7 days. */
export default function LeadPopup() {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const [email, setEmail] = useState("");
  const [phone, setPhone] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [state, setState] = useState<"idle" | "sending" | "done">("idle");
  const [error, setError] = useState("");
  const honeypot = useRef<HTMLInputElement>(null);
  const pathRef = useRef(pathname);
  pathRef.current = pathname;

  // One timer for the whole visit: the layout stays mounted while people move between pages.
  // While the cookie banner is still waiting for an answer the popup waits too,
  // then appears a little after it is answered, so the two never stack up.
  useEffect(() => {
    if (!due()) return;
    let t: ReturnType<typeof setTimeout>;
    const show = () => {
      if (consentPending()) return;
      if (skip.test(pathRef.current) || !due()) return;
      try {
        localStorage.setItem(SHOWN_KEY, String(Date.now()));
      } catch {}
      setOpen(true);
    };
    const start = Date.now();
    t = setTimeout(show, DELAY_MS);
    const onConsent = () => {
      clearTimeout(t);
      t = setTimeout(show, Math.max(DELAY_MS - (Date.now() - start), 8_000));
    };
    window.addEventListener(CONSENT_EVENT, onConsent);
    return () => {
      clearTimeout(t);
      window.removeEventListener(CONSENT_EVENT, onConsent);
    };
  }, []);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);

  if (!open || (skip.test(pathname) && state !== "done")) return null;

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const errs: Record<string, string> = {};
    const normal = normalizePhone(phone);
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) errs.email = "Enter a valid email address.";
    if (!normal) errs.phone = phoneError;
    setErrors(errs);
    if (Object.keys(errs).length) return;
    setState("sending");
    setError("");
    try {
      const res = await fetch("/api/enquiries", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: email.trim(), phone: normal, source: "popup", website: honeypot.current?.value ?? "", tracking: getTracking("website") }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        setErrors(data.fields ?? {});
        throw new Error(data.error ?? "Couldn't send. Please try again.");
      }
      try {
        localStorage.setItem(DONE_KEY, String(Date.now()));
      } catch {}
      setState("done");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't send. Please try again.");
      setState("idle");
    }
  }

  return (
    <div className="lead-popup" role="dialog" aria-labelledby="lead-popup-title" aria-describedby="lead-popup-desc">
      <button type="button" className="lead-popup-close" onClick={() => setOpen(false)} aria-label="Close">
        <Icon name="x" size={18} />
      </button>
      {state === "done" ? (
        <div role="status">
          <h2 id="lead-popup-title">Thank you!</h2>
          <p id="lead-popup-desc">Our counsellor will contact you within 24 hours.</p>
          <p className="lead-popup-more">
            Want a fuller answer? <Link href="/visa-check" onClick={() => setOpen(false)}>Take the 2-minute visa check</Link>
          </p>
        </div>
      ) : (
        <>
          <span className="lead-popup-badge">Free · No obligation</span>
          <h2 id="lead-popup-title">Get Your Free Visa Eligibility Assessment</h2>
          <p id="lead-popup-desc">Leave your email and mobile number and a counsellor will tell you which countries and courses you can apply for.</p>
          <form onSubmit={submit} noValidate>
            <label>
              <span className="sr-only">Email</span>
              <input type="email" placeholder="Your email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} aria-invalid={!!errors.email} />
            </label>
            {errors.email && <span className="field-error">{errors.email}</span>}
            <label className="phone-group">
              <span className="sr-only">Mobile number</span>
              {!phone.trim().startsWith("+") && <span className="phone-prefix">+977</span>}
              <input type="tel" placeholder="98XXXXXXXX" autoComplete="tel" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} aria-invalid={!!errors.phone} />
            </label>
            {errors.phone && <span className="field-error">{errors.phone}</span>}
            <input ref={honeypot} type="text" name="website" tabIndex={-1} autoComplete="off" className="hp" aria-hidden="true" />
            {error && (
              <p className="form-error" role="alert">
                {error}
              </p>
            )}
            <button className="btn btn-primary" disabled={state === "sending"}>
              {state === "sending" ? "Sending…" : "Get my free assessment"}
            </button>
          </form>
          <p className="lead-popup-fine">We only use your details to contact you about studying abroad.</p>
        </>
      )}
    </div>
  );
}
