"use client";

import { useEffect, useMemo, useState } from "react";
import OpeningHoursEditor from "@/components/admin/OpeningHoursEditor";
import { AdminApiError, adminApi, formatDateTime, type AdminSettings, type SettingsResponse } from "@/lib/admin";

type Errors = Record<string, string>;

const sections = [
  { id: "company", label: "Company details" },
  { id: "social", label: "Social & chat links" },
  { id: "whatsapp", label: "WhatsApp button" },
  { id: "payments", label: "Payment methods" },
  { id: "home", label: "Homepage" },
  { id: "about", label: "About page" },
  { id: "notifications", label: "Email alerts" },
];

export default function SettingsPage() {
  const [data, setData] = useState<SettingsResponse | null>(null);
  const [form, setForm] = useState<AdminSettings | null>(null);
  const [errors, setErrors] = useState<Errors>({});
  const [status, setStatus] = useState<{ ok: boolean; text: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testMsg, setTestMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    adminApi<SettingsResponse>("/settings")
      .then((d) => {
        setData(d);
        setForm(structuredClone(d.settings));
      })
      .catch((e) => setStatus({ ok: false, text: e.message }));
  }, []);

  const dirty = useMemo(() => !!data && !!form && JSON.stringify(data.settings) !== JSON.stringify(form), [data, form]);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  if (!form || !data) return status ? <div className="alert alert-error">{status.text}</div> : <div className="loading">Loading…</div>;

  // set("company.email", "x") updates one nested field
  function set(path: string, value: unknown) {
    setForm((f) => {
      const next = structuredClone(f!) as unknown as Record<string, Record<string, unknown>>;
      const [a, b] = path.split(".");
      if (b === undefined) (next as Record<string, unknown>)[a] = value;
      else next[a][b] = value;
      return next as unknown as AdminSettings;
    });
    setStatus(null);
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    setStatus(null);
    try {
      const d = await adminApi<SettingsResponse>("/settings", { method: "PUT", body: form });
      setData(d);
      setForm(structuredClone(d.settings));
      setStatus({ ok: true, text: "Saved. The website has been updated." });
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) {
        setErrors(err.fields);
        setStatus({ ok: false, text: "Please fix the highlighted fields." });
        const first = Object.keys(err.fields)[0];
        document.getElementById(`f-${first}`)?.focus();
      } else setStatus({ ok: false, text: err instanceof Error ? err.message : "Couldn't save." });
    } finally {
      setSaving(false);
    }
  }

  async function testEmail() {
    setTesting(true);
    setTestMsg(null);
    try {
      const r = await adminApi<{ to: string[] }>("/settings/test-email", { method: "POST", body: {} });
      setTestMsg({ ok: true, text: `Test email sent to ${r.to.join(", ")}.` });
    } catch (err) {
      setTestMsg({ ok: false, text: err instanceof Error ? err.message : "Sending failed." });
    } finally {
      setTesting(false);
    }
  }

  const get = (path: string): string => {
    const [a, b] = path.split(".");
    const v = (form as unknown as Record<string, Record<string, unknown>>)[a][b];
    return v === undefined || v === null ? "" : String(v);
  };

  const field = (path: string, label: string, opts: { hint?: string; type?: string; textarea?: boolean; placeholder?: string; required?: boolean } = {}) => (
    <div className="field">
      <label htmlFor={`f-${path}`}>
        {label} {opts.required && <span className="req">*</span>}
      </label>
      {opts.textarea ? (
        <textarea id={`f-${path}`} rows={3} value={get(path)} placeholder={opts.placeholder} onChange={(e) => set(path, e.target.value)} aria-invalid={!!errors[path]} />
      ) : (
        <input
          id={`f-${path}`}
          type={opts.type ?? "text"}
          value={get(path)}
          placeholder={opts.placeholder}
          aria-invalid={!!errors[path]}
          onChange={(e) => set(path, opts.type === "number" ? (e.target.value === "" ? 0 : Number(e.target.value)) : e.target.value)}
        />
      )}
      {errors[path] ? <p className="field-error">{errors[path]}</p> : opts.hint && <p className="hint">{opts.hint}</p>}
    </div>
  );

  return (
    <form onSubmit={save} noValidate>
      <div className="admin-head">
        <div>
          <h1>Company settings</h1>
          <p>Contact details, links and text shown across the website.</p>
        </div>
        <a className="btn btn-light" href="/" target="_blank" rel="noopener">
          View website ↗
        </a>
      </div>

      <div className="settings-layout">
        <nav className="settings-toc" aria-label="Settings sections">
          {sections.map((s) => (
            <a key={s.id} href={`#${s.id}`}>
              {s.label}
            </a>
          ))}
        </nav>

        <div>
          <section className="panel" id="company">
            <h2>Company details</h2>
            <p className="panel-desc">Shown in the header, footer, Contact page and search results.</p>
            {field("company.name", "Company name", { required: true })}
            {field("company.legalName", "Registered name", { required: true, hint: "Used in the footer and copyright line." })}
            <div className="form-row">
              {field("company.shortName", "Short name", { required: true, hint: "Used in browser tabs and emails." })}
              {field("company.copyrightYear", "Copyright year (first year)", { type: "number", required: true })}
            </div>
            {field("company.tagline", "Tagline", { textarea: true, hint: "One sentence shown in the footer." })}
            <div className="form-row">
              {field("company.email", "Email", { type: "email", required: true })}
              {field("company.phone", "Phone", { type: "tel", placeholder: "+977 1-XXXXXXX", hint: "Leave empty to hide." })}
            </div>
            {field("company.address", "Office address", { required: true })}
            <div className="form-row">
              {field("company.mapQuery", "Map location", { hint: "What to search on Google Maps for the Contact page map, e.g. the address or business name." })}
              {field("company.officeHours", "Office hours", { placeholder: "Sun–Fri, 10am–5pm", hint: "Shown on the Contact page. Leave empty to hide." })}
            </div>
            <OpeningHoursEditor value={form.company.openingHours ?? []} onChange={(v) => set("company.openingHours", v)} errors={errors} />
          </section>

          <section className="panel" id="social">
            <h2>Social & chat links</h2>
            <p className="panel-desc">Icons only appear on the website for links you fill in.</p>
            <div className="form-row">
              {field("social.facebook", "Facebook", { type: "url", placeholder: "https://facebook.com/yourpage" })}
              {field("social.messenger", "Facebook Messenger", { type: "url", placeholder: "https://m.me/yourpage" })}
              {field("social.whatsapp", "WhatsApp", { type: "url", placeholder: "https://wa.me/97798XXXXXXXX", hint: "Footer icon. The chat button uses the number in “WhatsApp button” below." })}
              {field("social.viber", "Viber", { placeholder: "viber://chat?number=%2B97798XXXXXXXX" })}
              {field("social.linkedin", "LinkedIn", { type: "url", placeholder: "https://linkedin.com/company/…" })}
              {field("social.instagram", "Instagram", { type: "url", placeholder: "https://instagram.com/…" })}
              {field("social.tiktok", "TikTok", { type: "url", placeholder: "https://www.tiktok.com/@…" })}
              {field("social.youtube", "YouTube", { type: "url", placeholder: "https://www.youtube.com/@…" })}
            </div>
          </section>

          <section className="panel" id="whatsapp">
            <h2>WhatsApp chat button</h2>
            <p className="panel-desc">The green button in the bottom-right corner of every page. It opens the WhatsApp app on phones and WhatsApp Web on computers.</p>
            <div className="form-row">
              {field("whatsapp.number", "WhatsApp number", {
                type: "tel",
                placeholder: "977 98XXXXXXXX",
                hint: "Full number with country code: 977 and the 10-digit mobile. Leave empty to hide the button.",
              })}
            </div>
            {field("whatsapp.message", "Pre-filled message", { textarea: true, hint: "Already typed for the student when the chat opens; they can change it before sending." })}
          </section>

          <section className="panel" id="payments">
            <h2>Payment methods</h2>
            <p className="panel-desc">Shown in the footer and on the Visa page.</p>
            <div className="checks">
              {data.paymentOptions.map((p) => (
                <label key={p} className="check">
                  <input
                    type="checkbox"
                    checked={form.payments.includes(p)}
                    onChange={(e) =>
                      set("payments", e.target.checked ? data.paymentOptions.filter((o) => o === p || form.payments.includes(o)) : form.payments.filter((x) => x !== p))
                    }
                  />
                  {p}
                </label>
              ))}
            </div>
            {errors.payments && <p className="field-error">{errors.payments}</p>}
          </section>

          <section className="panel" id="home">
            <h2>Homepage</h2>
            <p className="panel-desc">The large banner at the top of the homepage, and the numbers below it.</p>
            {field("home.heroEyebrow", "Small label above the headline")}
            <div className="form-row">
              {field("home.heroTitle", "Headline", { required: true })}
              {field("home.heroHighlight", "Highlighted words", { hint: "Shown after the headline in a colour gradient." })}
            </div>
            {field("home.heroLead", "Introduction", { textarea: true })}
            <div className="form-row">
              {field("home.yearsExperience", "Years of experience", { type: "number", hint: "Shown as “25+” in the banner and on the About page." })}
              {field("home.agents", "Real agents", { type: "number", hint: "Shown on the About page." })}
            </div>
            <div className="field" id="f-home.stats">
              <label>Numbers below the banner</label>
              <p className="hint" style={{ marginTop: 0 }}>They count up when visitors scroll to them. Only show numbers you can stand behind.</p>
              <div className="list-editor">
                {form.home.stats.map((st, i) => (
                  <div key={i}>
                    <div className="list-editor-row stat-row">
                      <input
                        type="number"
                        min={0}
                        aria-label={`Number ${i + 1}`}
                        value={st.value}
                        onChange={(e) => set("home.stats", form.home.stats.map((x, j) => (j === i ? { ...x, value: Number(e.target.value) || 0 } : x)))}
                      />
                      <input
                        aria-label={`Suffix ${i + 1}`}
                        placeholder="+"
                        maxLength={3}
                        value={st.suffix}
                        onChange={(e) => set("home.stats", form.home.stats.map((x, j) => (j === i ? { ...x, suffix: e.target.value } : x)))}
                      />
                      <input
                        aria-label={`Label ${i + 1}`}
                        placeholder="e.g. Visas Granted"
                        maxLength={40}
                        value={st.label}
                        onChange={(e) => set("home.stats", form.home.stats.map((x, j) => (j === i ? { ...x, label: e.target.value } : x)))}
                      />
                      <button type="button" className="btn btn-light btn-sm" onClick={() => set("home.stats", form.home.stats.filter((_, j) => j !== i))}>
                        Remove
                      </button>
                    </div>
                    {errors[`home.stats.${i}`] && <p className="field-error">{errors[`home.stats.${i}`]}</p>}
                  </div>
                ))}
              </div>
              {form.home.stats.length < 6 && (
                <button type="button" className="btn btn-light btn-sm" onClick={() => set("home.stats", [...form.home.stats, { value: 0, suffix: "+", label: "" }])}>
                  + Add a number
                </button>
              )}
              {errors["home.stats"] && <p className="field-error">{errors["home.stats"]}</p>}
            </div>
          </section>

          <section className="panel" id="about">
            <h2>About page</h2>
            {field("about.headline", "Headline", { required: true })}
            {field("about.subheading", "Subheading")}
            {field("about.description", "Description", { textarea: true, hint: "Leave a blank line between paragraphs." })}
            <div className="field">
              <label>Highlights</label>
              <div className="list-editor">
                {form.about.highlights.map((h, i) => (
                  <div className="list-editor-row" key={i}>
                    <input
                      value={h}
                      aria-label={`Highlight ${i + 1}`}
                      onChange={(e) => set("about.highlights", form.about.highlights.map((x, j) => (j === i ? e.target.value : x)))}
                    />
                    <button type="button" className="btn btn-light btn-sm" onClick={() => set("about.highlights", form.about.highlights.filter((_, j) => j !== i))}>
                      Remove
                    </button>
                  </div>
                ))}
                {form.about.highlights.length < 8 && (
                  <button type="button" className="link-btn" style={{ justifySelf: "start" }} onClick={() => set("about.highlights", [...form.about.highlights, ""])}>
                    + Add highlight
                  </button>
                )}
              </div>
              {errors["about.highlights"] ? <p className="field-error">{errors["about.highlights"]}</p> : <p className="hint">Shown as a ticked list.</p>}
            </div>
          </section>

          <section className="panel" id="notifications">
            <div className="panel-head">
              <h2>Email alerts</h2>
              {data.emailConfigured ? <span className="pill-ok">Email sending is set up</span> : <span className="pill-warn">Email sending not set up</span>}
            </div>
            <p className="panel-desc">Get an email every time someone sends an enquiry from the website. You can reply to it to answer the student directly.</p>
            {field("notifications.enquiryEmails", "Send new enquiries to", {
              placeholder: "info.kansasconsulting@gmail.com, counsellor@…",
              hint: "Separate several addresses with commas. Leave empty to turn alerts off.",
            })}
            {!data.emailConfigured && (
              <p className="hint">The server needs mail settings (SMTP) before alerts can be sent. Your developer can add these.</p>
            )}
            {data.emailConfigured && (
              <>
                <button type="button" className="btn btn-light" onClick={testEmail} disabled={testing || dirty}>
                  {testing ? "Sending…" : "Send a test email"}
                </button>
                {dirty && <span className="hint" style={{ marginLeft: "0.75rem" }}>Save first to test the new addresses.</span>}
                {testMsg && <div className={`alert ${testMsg.ok ? "alert-ok" : "alert-error"}`} style={{ marginTop: "1rem" }}>{testMsg.text}</div>}
              </>
            )}
          </section>

          <div className="save-bar">
            <button className="btn btn-primary" disabled={saving || !dirty}>
              {saving ? "Saving…" : "Save changes"}
            </button>
            {dirty && (
              <button type="button" className="btn btn-light" onClick={() => (setForm(structuredClone(data.settings)), setErrors({}), setStatus(null))}>
                Discard
              </button>
            )}
            <span className={`status${dirty ? " dirty" : ""}`} role="status">
              {status ? (
                <span style={{ color: status.ok ? "#047857" : "#b91c1c", fontWeight: 700 }}>{status.text}</span>
              ) : dirty ? (
                "You have unsaved changes"
              ) : data.updatedAt ? (
                `Last saved ${formatDateTime(data.updatedAt)}`
              ) : (
                "Showing the original website content"
              )}
            </span>
          </div>
        </div>
      </div>
    </form>
  );
}
