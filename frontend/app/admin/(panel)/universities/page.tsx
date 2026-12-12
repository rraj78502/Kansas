"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { adminApi, academicText, feeRange, formatDate, formatNumber, type University } from "@/lib/admin";

type Show = "all" | "partner" | "saved" | "missing" | "scholarships";

export default function UniversitiesPage() {
  const [items, setItems] = useState<University[] | null>(null);
  const [error, setError] = useState("");
  const [q, setQ] = useState("");
  const [show, setShow] = useState<Show>("all");
  const [region, setRegion] = useState("");

  useEffect(() => {
    adminApi<{ items: University[] }>("/universities")
      .then((d) => setItems(d.items))
      .catch((e) => setError(e.message));
  }, []);

  const counts = useMemo(() => {
    const list = items ?? [];
    return {
      all: list.length,
      partner: list.filter((u) => u.requirement?.partner).length,
      saved: list.filter((u) => u.requirement).length,
      missing: list.filter((u) => !u.requirement).length,
      scholarships: list.filter((u) => u.intlScholarships > 0).length,
    };
  }, [items]);

  const shown = useMemo(() => {
    const words = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    return (items ?? [])
      .filter((u) =>
        show === "partner"
          ? u.requirement?.partner
          : show === "saved"
            ? u.requirement
            : show === "missing"
              ? !u.requirement
              : show === "scholarships"
                ? u.intlScholarships > 0
                : true,
      )
      .filter((u) => !region || u.region === region)
      .filter((u) => words.every((w) => `${u.name} ${u.town} ${u.alias} ${u.ucasCode}`.toLowerCase().includes(w)))
      .sort((a, b) => Number(!!b.requirement?.partner) - Number(!!a.requirement?.partner) || a.name.localeCompare(b.name));
  }, [items, q, show, region]);
  const regions = useMemo(() => [...new Set((items ?? []).map((u) => u.region).filter(Boolean))].sort(), [items]);

  const tabs: { key: Show; label: string }[] = [
    { key: "all", label: "All" },
    { key: "partner", label: "Partners" },
    { key: "saved", label: "Requirements saved" },
    { key: "missing", label: "Not filled in yet" },
    { key: "scholarships", label: "International scholarships" },
  ];

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Universities</h1>
          <p>
            What each UK university asks of Nepali students: +2 and bachelor&apos;s minimums, IELTS, fees and deadlines. Saved details appear in the
            course finder.
          </p>
        </div>
      </div>

      <div className="toolbar">
        <input
          type="search"
          placeholder="Search by name, town or UCAS code"
          aria-label="Search universities"
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        <select aria-label="Region" value={region} onChange={(e) => setRegion(e.target.value)}>
          <option value="">All regions</option>
          {regions.map((r) => (
            <option key={r} value={r}>
              {r}
            </option>
          ))}
        </select>
      </div>
      <div className="tabs" role="tablist" aria-label="Show">
        {tabs.map((t) => (
          <button key={t.key} role="tab" aria-selected={show === t.key} className={show === t.key ? "active" : undefined} onClick={() => setShow(t.key)}>
            {t.label} ({formatNumber(counts[t.key])})
          </button>
        ))}
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>University</th>
              <th>Courses</th>
              <th>+2 / Bachelor&apos;s</th>
              <th>IELTS (UG / PG)</th>
              <th>Fees a year</th>
              <th>Checked</th>
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr>
                <td colSpan={6} className="empty">
                  Loading…
                </td>
              </tr>
            ) : shown.length === 0 ? (
              <tr>
                <td colSpan={6} className="empty">
                  No universities match.
                </td>
              </tr>
            ) : (
              shown.map((u) => {
                const r = u.requirement;
                const ug = r ? academicText(r.ugMinPercent, r.ugMinGpa) : "";
                const pg = r ? academicText(r.pgMinPercent, r.pgMinGpa) : "";
                const fees = r ? [feeRange(r.feeUgMin, r.feeUgMax), feeRange(r.feePgMin, r.feePgMax)] : ["", ""];
                return (
                  <tr key={u.id}>
                    <td>
                      <Link href={`/admin/universities/${encodeURIComponent(u.id)}`} className="uni-name">
                        {u.name}
                      </Link>
                      {r?.partner && <span className="tag uni-partner">Partner</span>}
                      <span className="sub">
                        {[u.town, u.region !== u.town && u.region, u.ucasCode && `UCAS ${u.ucasCode}`].filter(Boolean).join(" · ") ||
                          (u.courses === 0 ? "No longer in the course data" : "")}
                      </span>
                      {u.intlScholarships > 0 && (
                        <span className="sub">
                          {u.intlScholarships} international scholarship{u.intlScholarships === 1 ? "" : "s"}
                        </span>
                      )}
                    </td>
                    <td className="muted" style={{ whiteSpace: "nowrap" }}>
                      {formatNumber(u.ugCourses)} UG · {formatNumber(u.pgCourses)} PG
                    </td>
                    {r ? (
                      <>
                        <td>
                          {ug || "–"} <span className="muted">/</span> {pg || "–"}
                        </td>
                        <td>
                          {r.ieltsUgOverall?.toFixed(1) ?? "–"} <span className="muted">/</span> {r.ieltsPgOverall?.toFixed(1) ?? "–"}
                        </td>
                        <td style={{ whiteSpace: "nowrap" }}>
                          {fees[0] && <span className="sub-inline">UG {fees[0]}</span>}
                          {fees[1] && <span className="sub-inline">PG {fees[1]}</span>}
                          {!fees[0] && !fees[1] && "–"}
                        </td>
                        <td className="muted" style={{ whiteSpace: "nowrap" }}>
                          {r.verifiedOn ? formatDate(r.verifiedOn) : "Not checked"}
                          <span className="sub">{r.updatedBy}</span>
                        </td>
                      </>
                    ) : (
                      <td colSpan={4}>
                        <Link href={`/admin/universities/${encodeURIComponent(u.id)}`} className="link-btn">
                          Add requirements
                        </Link>
                      </td>
                    )}
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
      {items && (
        <p className="cf-help">
          {formatNumber(counts.saved)} of {formatNumber(counts.all)} universities have requirements saved.
          Start with your partner universities: mark them as partners so counsellors can filter the course finder to them.
        </p>
      )}
    </>
  );
}
