"use client";

import Image from "next/image";
import { useState } from "react";
import type { Student } from "@/lib/content";
import { countryByCode, flagUrl, type CountryCode } from "@/lib/site";


const palette = ["#0e7490", "#0f766e", "#1d4ed8", "#7c3aed", "#c2410c", "#be123c", "#047857", "#4338ca"];

function colorFor(name: string) {
  let hash = 0;
  for (const ch of name) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0;
  return palette[hash % palette.length];
}

function initials(name: string) {
  const parts = name.trim().split(/\s+/);
  return (parts[0][0] + (parts.length > 1 ? parts[parts.length - 1][0] : "")).toUpperCase();
}

/** Student photo, or a coloured circle with their initials when there is no photo. */
function Avatar({ student }: { student: Student }) {
  const [failed, setFailed] = useState(false);
  if (student.photo && !failed) {
    return (
      <div className="avatar avatar-photo">
        <Image
          src={student.photo}
          alt={`${student.name}, Kansas Study Consulting student`}
          fill
          sizes="120px"
          unoptimized={student.photo.startsWith("/api/")}
          onError={() => setFailed(true)}
        />
      </div>
    );
  }
  return (
    <div className="avatar" style={{ background: colorFor(student.name) }} role="img" aria-label={student.name}>
      {initials(student.name)}
    </div>
  );
}

/** limit: show at most this many cards (the home page shows a few, with a link to the rest). */
export default function Testimonials({ students, limit }: { students: Student[]; limit?: number }) {
  const [active, setActive] = useState<CountryCode | "all">("all");
  // Filter chips for the countries that actually have students, in first-seen order.
  const codes = [...new Set(students.map((s) => s.country))];
  const filters: { code: CountryCode | "all"; label: string }[] = [
    { code: "all", label: "All" },
    ...codes.map((c) => ({ code: c, label: countryByCode[c]?.short ?? c })),
  ];
  const shown = students.filter((s) => active === "all" || s.country === active).slice(0, limit);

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
      <div className="grid grid-4 student-grid">
        {shown.map((s) => {
          const country = countryByCode[s.country];
          if (!country) return null;
          return (
            <article key={s.id} className="card student-card">
              <Avatar student={s} />
              <h3>{s.name}</h3>
              <p className="student-country">
                {/* A flag image rather than an emoji: Windows doesn't draw flag emoji. */}
                <Image className="flag-icon" src={flagUrl(country.code)} alt="" width={22} height={16} unoptimized />
                {country.name}
              </p>
              <p className="course">{s.course}</p>
              {s.quote && (
                <blockquote className="student-quote">
                  <p>“{s.quote}”</p>
                </blockquote>
              )}
              <span className="visa-badge">
                <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="3" aria-hidden="true">
                  <path d="M20 6 9 17l-5-5" />
                </svg>
                VISA Granted
              </span>
            </article>
          );
        })}
      </div>
    </>
  );
}
