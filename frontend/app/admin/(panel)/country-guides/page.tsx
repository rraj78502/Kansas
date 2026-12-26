"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import RichText from "@/components/RichText";
import { AdminApiError, adminApi, can, type GuideSection, type GuideSectionKey } from "@/lib/admin";
import { guideLabels, guideOrder, isStale, nepalToday, shortDay } from "@/lib/departure";

type Country = { country: string; sections: number; oldestChecked: string | null };
const hints: Record<string, string> = {
  weather: "Seasons at the main intakes, what to wear on arrival, what is cheaper to buy there.",
  transport: "From the airport, student travel cards, how people get to campus.",
  emergency: "The emergency number and non-emergency police and health lines, from the government's own website.",
  healthcare: "How students see a doctor, what their visa health cover includes, registering with a doctor.",
  work: "The hours students may work in term and in holidays, as written on the student's visa and the official immigration site.",
  money_sim: "Opening a bank account, documents banks ask for, getting a local SIM.",
};
const title = (c: string) => c.replace(/\b\w/g, (x) => x.toUpperCase()).replace(/\bUsa\b/, "USA");

export default function CountryGuidesPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <CountryGuides />
    </Suspense>
  );
}

function CountryGuides() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { user } = useAdmin();
  const edit = can(user, "content.manage");
  const country = params.get("country") ?? "";
  const [countries, setCountries] = useState<Country[] | null>(null);
  const [newCountry, setNewCountry] = useState("");
  const [guide, setGuide] = useState<{ country: string; items: GuideSection[] } | null>(null);
  const [error, setError] = useState("");

  const loadCountries = () =>
    adminApi<{ items: Country[] }>("/country-guides")
      .then((d) => setCountries(d.items))
      .catch((e) => setError(e.message));
  useEffect(() => void loadCountries(), []);
  useEffect(() => {
    setGuide(null);
    if (country)
      adminApi<{ country: string; items: GuideSection[] }>(`/country-guides/${encodeURIComponent(country)}`)
        .then(setGuide)
        .catch((e) => setError(e.message));
  }, [country]);

  const go = (c: string) => router.replace(c ? `${pathname}?country=${encodeURIComponent(c)}` : pathname);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Country guides</h1>
          <p>
            What students going to each country should know on arrival. Write each section from official sources, list them, and set the date you checked. Students
            see a section only once it has text; after 12 months it is marked to check again.
          </p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      <div className="dp-countries">
        {countries?.map((c) => (
          <button key={c.country} className={`btn btn-sm ${guide?.country === c.country ? "btn-primary" : "btn-light"}`} onClick={() => go(c.country)}>
            {title(c.country)} <small>{c.sections}/6</small>
            {c.sections > 0 && isStale(c.oldestChecked) && <span className="dp-dot" title="A section needs checking" />}
          </button>
        ))}
        {edit && (
          <form
            className="dp-add-country"
            onSubmit={(e) => {
              e.preventDefault();
              if (newCountry.trim()) go(newCountry.trim());
              setNewCountry("");
            }}
          >
            <input aria-label="Another country" placeholder="Another country…" value={newCountry} onChange={(e) => setNewCountry(e.target.value)} />
            <button className="btn btn-sm btn-light">Open</button>
          </form>
        )}
      </div>

      {!country ? (
        <p className="muted">Choose a country.</p>
      ) : !guide ? (
        <div className="loading">Loading…</div>
      ) : (
        <>
          <h2 className="dp-guide-title">{title(guide.country)}</h2>
          {guideOrder.map((k) => (
            <SectionEditor
              key={`${guide.country}-${k}`}
              country={guide.country}
              section={k}
              initial={guide.items.find((g) => g.section === k)}
              edit={edit}
              onSaved={(items) => (setGuide({ country: guide.country, items }), loadCountries())}
            />
          ))}
        </>
      )}
    </>
  );
}

function SectionEditor({
  country,
  section,
  initial,
  edit,
  onSaved,
}: {
  country: string;
  section: GuideSectionKey;
  initial?: GuideSection;
  edit: boolean;
  onSaved: (items: GuideSection[]) => void;
}) {
  const [open, setOpen] = useState(false);
  const [body, setBody] = useState(initial?.body ?? "");
  const [sources, setSources] = useState(initial?.sources ?? "");
  const [checkedOn, setCheckedOn] = useState(initial?.checkedOn ?? "");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setFields({});
    setError("");
    try {
      const d = await adminApi<{ items: GuideSection[] }>(`/country-guides/${encodeURIComponent(country)}/${section}`, {
        method: "PUT",
        body: { body, sources, checkedOn: checkedOn || null },
      });
      setOpen(false);
      onSaved(d.items);
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  const has = !!initial?.body;
  return (
    <section className="panel dp-gsec">
      <div className="dp-gsec-head">
        <h3>{guideLabels[section]}</h3>
        <span>
          {has ? (
            isStale(initial?.checkedOn ?? null) ? (
              <span className="pill-warn in-mini">Check again</span>
            ) : (
              <span className="muted">
                Checked {shortDay(initial?.checkedOn ?? null)}
                {initial?.updatedByName && ` · ${initial.updatedByName}`}
              </span>
            )
          ) : (
            <span className="muted">Not written · students see “Ask your counsellor”</span>
          )}
          {edit && !open && (
            <button className="btn btn-sm btn-light" onClick={() => setOpen(true)}>
              {has ? "Edit" : "Write"}
            </button>
          )}
        </span>
      </div>
      {!open ? (
        has && (
          <>
            <RichText text={initial!.body} />
            <p className="dp-sources">
              <strong>Sources:</strong> {initial!.sources}
            </p>
          </>
        )
      ) : (
        <form onSubmit={save}>
          {error && <div className="alert alert-error">{error}</div>}
          <div className="field">
            <label htmlFor={`g-${section}-body`}>Text</label>
            <textarea id={`g-${section}-body`} rows={8} value={body} onChange={(e) => setBody(e.target.value)} placeholder={hints[section]} />
            <small className="muted">Blank line between paragraphs; start lines with “- ” for a list.</small>
            {fields.body && <span className="field-error">{fields.body}</span>}
          </div>
          <div className="field">
            <label htmlFor={`g-${section}-src`}>Sources</label>
            <textarea id={`g-${section}-src`} rows={2} value={sources} onChange={(e) => setSources(e.target.value)} placeholder="Links to the official pages you used" />
            {fields.sources && <span className="field-error">{fields.sources}</span>}
          </div>
          <div className="field" style={{ maxWidth: 260 }}>
            <label htmlFor={`g-${section}-checked`}>Checked on</label>
            <div style={{ display: "flex", gap: "0.5rem" }}>
              <input id={`g-${section}-checked`} type="date" value={checkedOn} onChange={(e) => setCheckedOn(e.target.value)} />
              <button type="button" className="btn btn-sm btn-light" onClick={() => setCheckedOn(nepalToday())}>
                Today
              </button>
            </div>
            {fields.checkedOn && <span className="field-error">{fields.checkedOn}</span>}
          </div>
          <div style={{ display: "flex", gap: "0.5rem" }}>
            <button className="btn btn-primary" disabled={saving}>
              {saving ? "Saving…" : "Save"}
            </button>
            <button type="button" className="btn btn-light" onClick={() => setOpen(false)}>
              Cancel
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
