"use client";

import { useEffect, useState } from "react";
import { consentPending, setConsent } from "@/lib/consent";

/** "We use cookies…" banner. Analytics only run after Accept. */
export default function CookieConsent() {
  const [open, setOpen] = useState(false);

  useEffect(() => setOpen(consentPending()), []);

  if (!open) return null;
  const answer = (v: "accepted" | "declined") => {
    setConsent(v);
    setOpen(false);
  };
  return (
    <div className="cookie-banner" role="region" aria-label="Cookie consent">
      <p>We use cookies to improve your experience.</p>
      <div className="cookie-actions">
        <button type="button" className="btn btn-outline btn-sm" onClick={() => answer("declined")}>
          Decline
        </button>
        <button type="button" className="btn btn-primary btn-sm" onClick={() => answer("accepted")}>
          Accept
        </button>
      </div>
    </div>
  );
}
