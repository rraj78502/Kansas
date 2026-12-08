"use client";

import Image from "next/image";
import { useState } from "react";
import { countryByCode, flagUrl, students, type CountryCode } from "@/lib/site";

const filters: { code: CountryCode | "all"; label: string }[] = [
  { code: "all", label: "All" },
  { code: "au", label: "Australia" },
  { code: "gb", label: "UK" },
  { code: "ca", label: "Canada" },
  { code: "us", label: "USA" },
];

const palette = ["#0e7490", "#0f766e", "#1d4ed8", "#7c3aed", "#c2410c", "#be123c", "#047857", "#4338ca"];

function colorFor(name: string) {
  let hash = 0;
  for (const ch of name) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0;
  return palette[hash % palette.length];
}

function initials(name: string) {
  const parts = name.split(" ");
  return (parts[0][0] + (parts.at(-1)?.[0] ?? "")).toUpperCase();
}

export default function Testimonials() {
  const [active, setActive] = useState<CountryCode | "all">("all");
  const shown = students.filter((s) => active === "all" || s.country === active);

  return (
    <>
      <div className="filter-bar" role="group" aria-label="Filter students by country">
        {filters.map((f) => (
          <button
            key={f.code}
            type="button"
            className={`chip${active === f.code ? " active" : ""}`}
            aria-pressed={active === f.code}
            onClick={() => setActive(f.code)}
          >
            {f.label}
          </button>
        ))}
      </div>
      <div className="grid grid-4">
        {shown.map((s) => (
          <article key={s.name} className="card student-card">
            <div className="avatar" style={{ background: colorFor(s.name) }} aria-hidden="true">
              {initials(s.name)}
            </div>
            <h3>{s.name}</h3>
            <p className="course">{s.course}</p>
            <span className="visa-badge">
              <Image src={flagUrl(s.country, 40)} alt="" width={20} height={14} unoptimized />
              Visa Granted &middot; {countryByCode[s.country].short}
            </span>
          </article>
        ))}
      </div>
    </>
  );
}
