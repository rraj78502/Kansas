"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { adminApi, can } from "@/lib/admin";
import { siteUrl } from "@/lib/site";

type Setup = { enabled: boolean; key: string; welcome: string };

export default function CheckinSetupPage() {
  const { user } = useAdmin();
  const manage = can(user, "checkins.setup");
  const [s, setS] = useState<Setup | null>(null);
  const [welcome, setWelcome] = useState("");
  const [qr, setQr] = useState("");
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");

  const apply = (d: Setup) => {
    setS(d);
    setWelcome(d.welcome);
  };
  useEffect(() => {
    adminApi<Setup>("/check-ins/setup")
      .then(apply)
      .catch((e) => setError(e.message));
  }, []);
  const link = s?.key ? `${siteUrl}/check-in/${s.key}` : "";
  useEffect(() => {
    if (!link) return;
    let cancelled = false;
    import("qrcode").then(async (QR) => {
      const png = await QR.toDataURL(link, { margin: 2, width: 1024, errorCorrectionLevel: "M", color: { dark: "#0b1f33", light: "#ffffff" } });
      if (!cancelled) setQr(png);
    });
    return () => {
      cancelled = true;
    };
  }, [link]);

  async function save(body: Partial<Setup> & { newKey?: boolean }, done: string) {
    setMsg("");
    setError("");
    try {
      apply(await adminApi<Setup>("/check-ins/setup", { method: "PUT", body: { enabled: s?.enabled ?? false, welcome, ...body } }));
      setMsg(done);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't save.");
    }
  }

  if (!s) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;

  return (
    <>
      <div className="no-print">
        <Link href="/admin/check-ins" className="back-link">
          ← Reception
        </Link>
        <div className="admin-head">
          <div>
            <h1>QR check-in</h1>
            <p>Put the poster at the entrance. Visitors scan it, fill in four fields and get a queue number on their phone.</p>
          </div>
          {s.key && (
            <button className="btn btn-primary" onClick={() => window.print()}>
              Print poster
            </button>
          )}
        </div>
        {error && <div className="alert alert-error">{error}</div>}
        {msg && <div className="alert alert-ok">{msg}</div>}

        <section className="panel">
          <h2>Status</h2>
          <p>
            QR check-in is <strong>{s.enabled ? "on" : "off"}</strong>.{" "}
            {s.enabled ? "Visitors can check in with the poster." : "The poster shows “Check-in isn't open” until it is turned on."}
          </p>
          {manage ? (
            <>
              <div className="field">
                <label htmlFor="cs-welcome">Welcome line on the form (optional)</label>
                <input id="cs-welcome" maxLength={300} value={welcome} onChange={(e) => setWelcome(e.target.value)} placeholder="Welcome to Kansas! Tell us who you are and we'll call you shortly." />
              </div>
              <div className="vp-actions">
                <button className="btn btn-primary" onClick={() => save({ enabled: !s.enabled }, s.enabled ? "Check-in turned off." : "Check-in turned on.")}>
                  {s.enabled ? "Turn off" : "Turn on"}
                </button>
                <button className="btn btn-light" onClick={() => save({}, "Saved.")}>
                  Save welcome line
                </button>
                {s.key && (
                  <button
                    className="link-btn vp-del"
                    onClick={() => {
                      if (window.confirm("Make a new QR code? Printed posters with the old code will stop working.")) void save({ newKey: true }, "New code made. Print the new poster.");
                    }}
                  >
                    Replace the code
                  </button>
                )}
              </div>
              <p className="muted">Replace the code if a photo of the poster is shared online and people check in without being here.</p>
            </>
          ) : (
            <p className="muted">A Manager can turn check-in on or off.</p>
          )}
        </section>

        {link && (
          <section className="panel">
            <h2>Link</h2>
            <p>
              <a href={link} target="_blank" rel="noreferrer">
                {link}
              </a>
            </p>
            <p className="muted">Open it on the office tablet to use as a check-in kiosk. After each check-in, tap “Check in someone else”.</p>
            {qr && (
              <a className="btn btn-light btn-sm" href={qr} download="kansas-check-in-qr.png">
                Download QR image
              </a>
            )}
          </section>
        )}
      </div>

      {qr && (
        <article className="ci-poster" aria-label="Poster preview">
          <p className="ci-poster-kicker">Kansas Study Consulting</p>
          <h2>Welcome! Please check in</h2>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={qr} alt="QR code to check in" width={360} height={360} />
          <ol>
            <li>Open your phone camera and point it at the code.</li>
            <li>Fill in your name, phone and why you&apos;re here.</li>
            <li>Take a seat. Your number shows on your phone and we&apos;ll call you.</li>
          </ol>
          <p className="ci-poster-foot">No phone? Just tell the front desk.</p>
        </article>
      )}
    </>
  );
}
