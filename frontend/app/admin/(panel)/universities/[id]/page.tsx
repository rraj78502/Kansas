"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import {
  AdminApiError,
  adminApi,
  foundationLabels,
  formatDate,
  formatDateTime,
  formatNumber,
  scholarshipValue,
  type Foundation,
  type University,
  type UniversityRequirement,
} from "@/lib/admin";

// Form state keeps numbers as text so a half-typed "6." doesn't jump about.
type NumKey =
  | "ugMinPercent"
  | "ugMinGpa"
  | "pgMinPercent"
  | "pgMinGpa"
  | "ieltsUgOverall"
  | "ieltsUgMin"
  | "ieltsPgOverall"
  | "ieltsPgMin"
  | "feeUgMin"
  | "feeUgMax"
  | "feePgMin"
  | "feePgMax"
  | "deposit";
type TextKey = "englishWaiver" | "otherTests" | "scholarships" | "intakes" | "deadlines" | "nepalUrl" | "notes";
type Form = Record<NumKey, string> &
  Record<TextKey, string> & { partner: boolean; ugFoundation: Foundation; pgThreeYearOk: "" | "yes" | "no"; verifiedOn: string };

const numKeys: NumKey[] = [
  "ugMinPercent",
  "ugMinGpa",
  "pgMinPercent",
  "pgMinGpa",
  "ieltsUgOverall",
  "ieltsUgMin",
  "ieltsPgOverall",
  "ieltsPgMin",
  "feeUgMin",
  "feeUgMax",
  "feePgMin",
  "feePgMax",
  "deposit",
];
const intKeys = new Set<NumKey>(["feeUgMin", "feeUgMax", "feePgMin", "feePgMax", "deposit"]);
const textKeys: TextKey[] = ["englishWaiver", "otherTests", "scholarships", "intakes", "deadlines", "nepalUrl", "notes"];

function toForm(r: UniversityRequirement | null): Form {
  const f = { partner: r?.partner ?? false, ugFoundation: r?.ugFoundation ?? "", verifiedOn: r?.verifiedOn ?? "" } as Form;
  for (const k of numKeys) f[k] = r?.[k] == null ? "" : String(r[k]);
  for (const k of textKeys) f[k] = r?.[k] ?? "";
  f.pgThreeYearOk = r?.pgThreeYearOk == null ? "" : r.pgThreeYearOk ? "yes" : "no";
  return f;
}

const today = () => new Date().toISOString().slice(0, 10);

export default function UniversityPage() {
  const { id } = useParams<{ id: string }>();
  const [u, setU] = useState<University | null>(null);
  const [f, setF] = useState<Form>(toForm(null));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saved, setSaved] = useState("");
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [confirm, setConfirm] = useState(false);

  useEffect(() => {
    adminApi<University>(`/universities/${encodeURIComponent(id)}`)
      .then((d) => {
        setU(d);
        setF(toForm(d.requirement));
      })
      .catch((e) => setError(e.message));
  }, [id]);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  function set<K extends keyof Form>(k: K, v: Form[K]) {
    setF((old) => ({ ...old, [k]: v }));
    setDirty(true);
    setSaved("");
    if (errors[k]) setErrors((e) => ({ ...e, [k]: "" }));
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const body: Record<string, unknown> = { partner: f.partner, ugFoundation: f.ugFoundation, verifiedOn: f.verifiedOn || null };
    const local: Record<string, string> = {};
    for (const k of numKeys) {
      const v = f[k].trim().replace(/[£,%\s]/g, "");
      if (v === "") body[k] = null;
      else if (!Number.isFinite(Number(v)) || (intKeys.has(k) && !/^\d+$/.test(v))) local[k] = intKeys.has(k) ? "Enter a whole number of pounds." : "Enter a number.";
      else body[k] = Number(v);
    }
    for (const k of textKeys) body[k] = f[k];
    body.pgThreeYearOk = f.pgThreeYearOk === "" ? null : f.pgThreeYearOk === "yes";
    if (Object.keys(local).length) {
      setErrors(local);
      setError("Some fields need fixing.");
      return;
    }
    setSaving(true);
    setErrors({});
    setError("");
    try {
      const r = await adminApi<UniversityRequirement>(`/universities/${encodeURIComponent(id)}`, { method: "PUT", body });
      setU((old) => (old ? { ...old, requirement: r } : old));
      setF(toForm(r));
      setDirty(false);
      setSaved("Saved. The course finder now shows these details.");
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) {
        setErrors(err.fields);
        setError("Some fields need fixing.");
      } else setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  async function clear() {
    setSaving(true);
    try {
      await adminApi(`/universities/${encodeURIComponent(id)}`, { method: "DELETE" });
      setU((old) => (old ? { ...old, requirement: null } : old));
      setF(toForm(null));
      setDirty(false);
      setSaved("Requirements cleared.");
      setConfirm(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't clear.");
    } finally {
      setSaving(false);
    }
  }

  const field = (k: NumKey | TextKey, label: string, opts: { hint?: string; suffix?: string; prefix?: string; wide?: boolean; area?: boolean; placeholder?: string } = {}) => (
    <div className={`field${opts.wide ? " uni-wide" : ""}`}>
      <label htmlFor={`u-${k}`}>{label}</label>
      {opts.area ? (
        <textarea
          id={`u-${k}`}
          rows={3}
          value={f[k]}
          placeholder={opts.placeholder}
          onChange={(e) => set(k, e.target.value)}
          aria-invalid={!!errors[k]}
          aria-describedby={opts.hint ? `u-${k}-hint` : undefined}
        />
      ) : (
        <span className={opts.prefix || opts.suffix ? "uni-affix" : undefined}>
          {opts.prefix && <span aria-hidden="true">{opts.prefix}</span>}
          <input
            id={`u-${k}`}
            value={f[k]}
            inputMode={(numKeys as string[]).includes(k) ? "decimal" : k === "nepalUrl" ? "url" : undefined}
            placeholder={opts.placeholder}
            onChange={(e) => set(k, e.target.value)}
            aria-invalid={!!errors[k]}
            aria-describedby={opts.hint ? `u-${k}-hint` : undefined}
          />
          {opts.suffix && <span aria-hidden="true">{opts.suffix}</span>}
        </span>
      )}
      {opts.hint && (
        <p className="hint" id={`u-${k}-hint`}>
          {opts.hint}
        </p>
      )}
      {errors[k] && <p className="field-error">{errors[k]}</p>}
    </div>
  );

  if (!u)
    return (
      <>
        <p>
          <Link href="/admin/universities" className="link-btn">
            Back to universities
          </Link>
        </p>
        {error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>}
      </>
    );

  const r = u.requirement;
  return (
    <form onSubmit={save} noValidate>
      <p>
        <Link href="/admin/universities" className="link-btn">
          Back to universities
        </Link>
      </p>
      <div className="admin-head">
        <div>
          <h1>{u.name}</h1>
          <p>
            {[u.town, `${formatNumber(u.ugCourses)} undergraduate and ${formatNumber(u.pgCourses)} postgraduate courses`].filter(Boolean).join(" · ")}
            {" · "}
            <Link href={`/admin/courses?provider=${encodeURIComponent(u.name)}`} className="link-btn">
              See courses
            </Link>
          </p>
          <p className="uni-ids">
            {u.website && (
              <a href={u.website} target="_blank" rel="noopener noreferrer" className="link-btn">
                {u.website.replace(/^https?:\/\//, "")} <Icon name="external" size={12} />
              </a>
            )}
            {u.region && <span>{u.region}</span>}
            {u.ucasCode && <span>UCAS code {u.ucasCode}</span>}
            {u.ukprn && <span>UKPRN {u.ukprn}</span>}
          </p>
        </div>
      </div>
      {r?.updatedAt && (
        <p className="muted uni-meta">
          Last saved {formatDateTime(r.updatedAt)}
          {r.updatedBy && ` by ${r.updatedBy}`}
          {r.verifiedOn && `; details checked on ${formatDate(r.verifiedOn)}`}.
        </p>
      )}
      {error && <div className="alert alert-error">{error}</div>}

      <section className="panel">
        <label className="cf-check uni-partner-check">
          <input type="checkbox" checked={f.partner} onChange={(e) => set("partner", e.target.checked)} /> We are a partner or recruiting agent for this university
        </label>
      </section>

      <section className="panel">
        <h2>Undergraduate (with +2 / NEB)</h2>
        <div className="uni-grid">
          {field("ugMinPercent", "Minimum +2 percentage", { suffix: "%", placeholder: "e.g. 60" })}
          {field("ugMinGpa", "or minimum +2 GPA", { placeholder: "e.g. 2.8", hint: "Out of 4.0, as on NEB grade sheets." })}
          <div className="field uni-wide">
            <label htmlFor="u-ugFoundation">Foundation year</label>
            <select id="u-ugFoundation" value={f.ugFoundation} onChange={(e) => set("ugFoundation", e.target.value as Foundation)} aria-invalid={!!errors.ugFoundation}>
              {(Object.keys(foundationLabels) as Foundation[]).map((k) => (
                <option key={k} value={k}>
                  {foundationLabels[k]}
                </option>
              ))}
            </select>
            {errors.ugFoundation && <p className="field-error">{errors.ugFoundation}</p>}
          </div>
        </div>
      </section>

      <section className="panel">
        <h2>Postgraduate (with a Nepali bachelor&apos;s)</h2>
        <div className="uni-grid">
          {field("pgMinPercent", "Minimum bachelor's percentage", { suffix: "%", placeholder: "e.g. 55", hint: "Many universities equate a UK 2:1 to 60–65% and a 2:2 to 50–55%." })}
          {field("pgMinGpa", "or minimum bachelor's GPA", { placeholder: "e.g. 3.0", hint: "Out of 4.0." })}
          <div className="field uni-wide">
            <label htmlFor="u-three">Accepts a 3-year bachelor&apos;s degree?</label>
            <select id="u-three" value={f.pgThreeYearOk} onChange={(e) => set("pgThreeYearOk", e.target.value as Form["pgThreeYearOk"])}>
              <option value="">Not known</option>
              <option value="yes">Yes</option>
              <option value="no">No, 4-year degree needed</option>
            </select>
          </div>
        </div>
      </section>

      <section className="panel">
        <h2>English</h2>
        <div className="uni-grid">
          {field("ieltsUgOverall", "IELTS overall, undergraduate", { placeholder: "e.g. 6.0" })}
          {field("ieltsUgMin", "Lowest band, undergraduate", { placeholder: "e.g. 5.5" })}
          {field("ieltsPgOverall", "IELTS overall, postgraduate", { placeholder: "e.g. 6.5" })}
          {field("ieltsPgMin", "Lowest band, postgraduate", { placeholder: "e.g. 6.0" })}
          {field("englishWaiver", "English waiver", {
            wide: true,
            area: true,
            placeholder: "e.g. NEB English grade B+ or above accepted instead of IELTS for undergraduate",
          })}
          {field("otherTests", "Other tests accepted", { wide: true, placeholder: "e.g. PTE Academic 59, TOEFL iBT 80, Duolingo 105, Oxford ELLT" })}
        </div>
      </section>

      <section className="panel">
        <h2>Fees, deposit and dates</h2>
        <div className="uni-grid">
          {field("feeUgMin", "Undergraduate fee a year, from", { prefix: "£", placeholder: "e.g. 17500" })}
          {field("feeUgMax", "to", { prefix: "£", placeholder: "e.g. 22000" })}
          {field("feePgMin", "Postgraduate fee a year, from", { prefix: "£", placeholder: "e.g. 18000" })}
          {field("feePgMax", "to", { prefix: "£", placeholder: "e.g. 24500" })}
          {field("deposit", "Deposit before CAS", { prefix: "£", placeholder: "e.g. 5000" })}
          {field("intakes", "Intakes", { placeholder: "e.g. January, May, September" })}
          {field("deadlines", "Deadlines for international students", { wide: true, area: true, placeholder: "e.g. September intake: apply by 30 June; CAS deposit by 31 July" })}
          {field("scholarships", "Scholarships for Nepali or international students", {
            wide: true,
            area: true,
            placeholder: "e.g. International Merit Scholarship £3,000 off the first year, automatic for 65%+",
          })}
        </div>
      </section>

      <section className="panel">
        <h2>Source</h2>
        <div className="uni-grid">
          {field("nepalUrl", "University's page for Nepali students", { wide: true, placeholder: "https://…" })}
          <div className="field">
            <label htmlFor="u-verified">Checked on</label>
            <span className="uni-affix">
              <input id="u-verified" type="date" max={today()} value={f.verifiedOn} onChange={(e) => set("verifiedOn", e.target.value)} aria-invalid={!!errors.verifiedOn} />
              <button type="button" className="link-btn" onClick={() => set("verifiedOn", today())}>
                Today
              </button>
            </span>
            {errors.verifiedOn && <p className="field-error">{errors.verifiedOn}</p>}
          </div>
          {field("notes", "Notes for counsellors", { wide: true, area: true, placeholder: "Anything else: interview style, gap years, subjects that need maths…" })}
        </div>
        {f.nepalUrl && /^https?:\/\//.test(f.nepalUrl) && (
          <p>
            <a href={f.nepalUrl} target="_blank" rel="noopener noreferrer" className="link-btn">
              Open the page <Icon name="external" size={13} />
            </a>
          </p>
        )}
      </section>

      <section className="panel">
        <h2>Scholarships listed on UCAS ({u.scholarships?.length ?? 0})</h2>
        {!u.scholarships?.length ? (
          <p className="muted">UCAS lists no scholarships for this university. Check its own scholarships page.</p>
        ) : (
          <>
            <p className="muted uni-sch-intro">From the UCAS scholarship data. Read-only; record Nepal-specific awards in the Scholarships field above.</p>
            <ul className="uni-sch">
              {u.scholarships.map((s) => {
                const intl = s.nationalities.includes("International");
                return (
                  <li key={s.id} className={intl ? undefined : "uni-sch-home"}>
                    <span>
                      <strong>{s.name}</strong>
                      <span className="sub">
                        {[s.levels.join(" and "), `for ${s.nationalities.join(", ")} students`, s.deadline && `apply by ${formatDate(s.deadline)}`, s.places && `${s.places} places`]
                          .filter(Boolean)
                          .join(" · ")}
                      </span>
                    </span>
                    <span className="uni-sch-value">{scholarshipValue(s)}</span>
                  </li>
                );
              })}
            </ul>
          </>
        )}
      </section>

      <div className="uni-actions">
        {saved && (
          <span className="uni-saved" role="status">
            <Icon name="check" size={16} /> {saved}
          </span>
        )}
        {r && (
          <button type="button" className="btn btn-light danger" onClick={() => setConfirm(true)} disabled={saving}>
            Clear all
          </button>
        )}
        <button type="submit" className="btn btn-primary" disabled={saving || (!dirty && !!r)}>
          {saving ? "Saving…" : "Save"}
        </button>
      </div>

      {confirm && (
        <ConfirmDialog
          title="Clear these requirements?"
          message={`Everything saved for ${u.name} will be removed, including the partner mark. The course finder will show "Check" for its courses.`}
          confirmLabel="Clear"
          busyLabel="Clearing…"
          busy={saving}
          onConfirm={clear}
          onCancel={() => setConfirm(false)}
        />
      )}
    </form>
  );
}
