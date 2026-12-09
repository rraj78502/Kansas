"use client";

import type { OpeningHours, Weekday } from "@/lib/content";

const days: { code: Weekday; label: string }[] = [
  { code: "Su", label: "Sun" },
  { code: "Mo", label: "Mon" },
  { code: "Tu", label: "Tue" },
  { code: "We", label: "Wed" },
  { code: "Th", label: "Thu" },
  { code: "Fr", label: "Fri" },
  { code: "Sa", label: "Sat" },
];

type Props = { value: OpeningHours[]; onChange: (v: OpeningHours[]) => void; errors: Record<string, string> };

/** Rows of "these days, from–to", for the opening hours search engines read. */
export default function OpeningHoursEditor({ value, onChange, errors }: Props) {
  const update = (i: number, patch: Partial<OpeningHours>) => onChange(value.map((h, j) => (j === i ? { ...h, ...patch } : h)));
  return (
    <div className="field" id="f-company.openingHours">
      <span className="label">Opening hours for search engines</span>
      {value.map((h, i) => (
        <div className="hours-row" key={i}>
          <div className="day-picks" role="group" aria-label={`Days for row ${i + 1}`}>
            {days.map((d) => (
              <label key={d.code} className={`day-pick${h.days.includes(d.code) ? " on" : ""}`}>
                <input
                  type="checkbox"
                  checked={h.days.includes(d.code)}
                  onChange={(e) =>
                    update(i, { days: e.target.checked ? days.map((x) => x.code).filter((c) => c === d.code || h.days.includes(c)) : h.days.filter((c) => c !== d.code) })
                  }
                />
                {d.label}
              </label>
            ))}
          </div>
          <input type="time" aria-label="Opens" value={h.opens} onChange={(e) => update(i, { opens: e.target.value })} />
          <span>to</span>
          <input type="time" aria-label="Closes" value={h.closes} onChange={(e) => update(i, { closes: e.target.value })} />
          <button type="button" className="btn btn-light btn-sm" onClick={() => onChange(value.filter((_, j) => j !== i))}>
            Remove
          </button>
          {errors[`company.openingHours.${i}`] && <p className="field-error">{errors[`company.openingHours.${i}`]}</p>}
        </div>
      ))}
      {value.length < 7 && (
        <button
          type="button"
          className="btn btn-light btn-sm"
          onClick={() => onChange([...value, { days: value.length ? [] : ["Su", "Mo", "Tu", "We", "Th", "Fr"], opens: "10:00", closes: "17:00" }])}
        >
          + Add opening hours
        </button>
      )}
      <p className="hint">Google shows these in search results and on Maps. Days not listed count as closed. Leave empty if you don&apos;t want hours shown.</p>
    </div>
  );
}
