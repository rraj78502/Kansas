"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import Pager from "@/components/admin/Pager";
import Icon from "@/components/Icon";
import Link from "next/link";
import {
  academicText,
  adminApi,
  assessFit,
  courseStart,
  emptyProfile,
  feeRange,
  fitLabels,
  foundationLabels,
  ieltsText,
  profileIsEmpty,
  scholarshipValue,
  type Fit,
  type StudentProfile,
  type University,
  type UniversityRequirement,
  coursePoints,
  formatDate,
  formatNumber,
  ucasCourseUrl,
  type Course,
  type CourseDetail,
  type CourseFilters,
  type Paged,
} from "@/lib/admin";

const SHORTLIST_KEY = "kansas-course-shortlist";
const PROFILE_KEY = "kansas-course-student";

type Reqs = Map<string, UniversityRequirement>;

/** Saved university requirements, keyed by UCAS provider id. */
function useRequirements(): Reqs {
  const [reqs, setReqs] = useState<Reqs>(new Map());
  useEffect(() => {
    adminApi<{ items: University[] }>("/universities")
      .then((d) => setReqs(new Map(d.items.filter((u) => u.requirement).map((u) => [u.id, u.requirement!]))))
      .catch(() => setReqs(new Map()));
  }, []);
  return reqs;
}

/** The student being checked; kept for this browser tab only. */
function useProfile() {
  const [profile, setProfile] = useState<StudentProfile>(emptyProfile);
  useEffect(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(PROFILE_KEY) ?? "null");
      if (saved) setProfile({ ...emptyProfile, ...saved });
    } catch {
      // ignore a damaged value
    }
  }, []);
  const save = useCallback((next: StudentProfile) => {
    setProfile(next);
    try {
      if (profileIsEmpty(next)) sessionStorage.removeItem(PROFILE_KEY);
      else sessionStorage.setItem(PROFILE_KEY, JSON.stringify(next));
    } catch {
      // storage blocked: the check still works on this page
    }
  }, []);
  return [profile, save] as const;
}

function FitBadge({ fit }: { fit: Fit }) {
  return <span className={`fit fit-${fit.status}`}>{fitLabels[fit.status]}</span>;
}

/** One line per course for the "For Nepali students" column. */
function reqSummary(r: UniversityRequirement | undefined, level: string): string {
  if (!r) return "";
  const pg = level === "Postgraduate";
  const academic = pg ? academicText(r.pgMinPercent, r.pgMinGpa) : academicText(r.ugMinPercent, r.ugMinGpa);
  const ielts = pg ? r.ieltsPgOverall : r.ieltsUgOverall;
  return [academic && `${pg ? "Bachelor's" : "+2"} ${academic}`, ielts != null && `IELTS ${ielts.toFixed(1)}`].filter(Boolean).join(" · ");
}

export default function CoursesPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <CourseFinder />
    </Suspense>
  );
}

function useShortlist() {
  const [list, setList] = useState<Course[]>([]);
  useEffect(() => {
    try {
      setList(JSON.parse(localStorage.getItem(SHORTLIST_KEY) ?? "[]"));
    } catch {
      setList([]);
    }
  }, []);
  const save = useCallback((next: Course[]) => {
    setList(next);
    try {
      localStorage.setItem(SHORTLIST_KEY, JSON.stringify(next));
    } catch {
      // storage full or blocked: the list still works until the page closes
    }
  }, []);
  const has = (id: string) => list.some((c) => c.id === id);
  const toggle = (c: Course) => save(has(c.id) ? list.filter((x) => x.id !== c.id) : [...list, c]);
  return { list, has, toggle, clear: () => save([]), remove: (id: string) => save(list.filter((x) => x.id !== id)) };
}

/** Plain text for WhatsApp or email. */
function shortlistText(list: Course[], reqs: Reqs): string {
  return list
    .map((c, i) => {
      const r = reqs.get(c.providerId);
      const pg = c.level === "Postgraduate";
      const fee = r && (pg ? feeRange(r.feePgMin, r.feePgMax) : feeRange(r.feeUgMin, r.feeUgMax));
      const summary = reqSummary(r, c.level);
      return [
        `${i + 1}. ${c.title} (${c.qualification || c.level})`,
        `   ${c.provider}${c.campus ? `, ${c.campus}` : ""}`,
        `   ${[c.duration, c.mode.toLowerCase(), `starts ${courseStart(c)}`].filter(Boolean).join(", ")}`,
        c.tariffMin != null ? `   UCAS points: ${coursePoints(c)}` : "",
        summary ? `   Entry for Nepali students: ${summary}` : "",
        fee ? `   Tuition: ${fee} a year` : "",
        `   ${ucasCourseUrl(c)}`,
      ]
        .filter(Boolean)
        .join("\n");
    })
    .join("\n\n");
}

function CourseFinder() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const get = (k: string) => params.get(k) ?? "";
  const q = get("q");
  const points = get("points");
  const intl = params.get("intl") !== "0"; // on by default: our students apply as international students
  const page = Number(get("page") || "1") || 1;
  const filterKeys = ["level", "year", "mode", "country", "provider", "sort"] as const;

  const [filters, setFilters] = useState<CourseFilters | null>(null);
  const [data, setData] = useState<Paged<Course> | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(q);
  const [pointsInput, setPointsInput] = useState(points);
  const [openId, setOpenId] = useState<string | null>(null);
  const [showList, setShowList] = useState(false);
  const shortlist = useShortlist();
  const reqs = useRequirements();
  const [profile, setProfile] = useProfile();
  const [showCheck, setShowCheck] = useState(false);
  const checking = !profileIsEmpty(profile);

  useEffect(() => setSearch(q), [q]);
  useEffect(() => setPointsInput(points), [points]);

  useEffect(() => {
    adminApi<CourseFilters>("/courses/filters").then(setFilters).catch((e) => setError(e.message));
  }, []);

  const query = params.toString();
  useEffect(() => {
    const qs = new URLSearchParams();
    for (const k of ["q", "points", "page", "partner", "saved", ...filterKeys]) if (params.get(k)) qs.set(k, params.get(k)!);
    if (intl) qs.set("intl", "1");
    setLoading(true);
    adminApi<Paged<Course>>(`/courses?${qs}`)
      .then((d) => {
        setData(d);
        setError("");
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query]);

  function update(next: Record<string, string>) {
    // Read the live address, not the render's params: two debounced inputs
    // can fire back to back, and the second must keep the first's change.
    const qs = new URLSearchParams(window.location.search);
    for (const [k, v] of Object.entries(next)) {
      if (v) qs.set(k, v);
      else qs.delete(k);
    }
    if (!("page" in next)) qs.delete("page");
    router.replace(`${pathname}${qs.size ? `?${qs}` : ""}`);
  }

  // Debounce typing.
  useEffect(() => {
    if (search.trim() === q) return;
    const t = setTimeout(() => update({ q: search.trim() }), 350);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);
  useEffect(() => {
    if (pointsInput === points || (pointsInput !== "" && !/^\d{1,3}$/.test(pointsInput))) return;
    const t = setTimeout(() => update({ points: pointsInput }), 450);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pointsInput]);

  const unis = params.get("partner") ? "partner" : params.get("saved") ? "saved" : "";
  const anyFilter = q || points || !intl || unis || filterKeys.some((k) => params.get(k));
  const select = (key: (typeof filterKeys)[number], label: string, options: { value: string; label: string }[], all: string) => (
    <select aria-label={label} value={get(key)} onChange={(e) => update({ [key]: e.target.value })}>
      <option value="">{all}</option>
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
  const facet = (list: CourseFilters["levels"] | undefined) => (list ?? []).map((f) => ({ value: f.value, label: `${f.value} (${formatNumber(f.count)})` }));

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Course finder</h1>
          <p>
            {filters ? `${formatNumber(filters.total)} UK courses from UCAS data` : "UK courses from UCAS data"}
            {filters?.imported && `, loaded ${formatDate(filters.imported)}`}. For counsellors only; not shown on the website.
          </p>
        </div>
        <div className="row-actions">
          <button className={`btn ${checking ? "btn-primary" : "btn-light"}`} onClick={() => setShowCheck((v) => !v)} aria-expanded={showCheck} aria-controls="cf-check">
            <Icon name="user" size={16} /> {checking ? "Checking a student" : "Check a student"}
          </button>
          <button className="btn btn-light" onClick={() => setShowList(true)} disabled={shortlist.list.length === 0}>
            <Icon name="file" size={16} /> Shortlist ({shortlist.list.length})
          </button>
        </div>
      </div>
      {showCheck && <StudentCheck profile={profile} onChange={setProfile} onClose={() => setShowCheck(false)} saved={reqs.size} />}

      <div className="toolbar">
        <input
          type="search"
          placeholder="Course, subject or university, e.g. nursing, data science, Leeds"
          aria-label="Search courses"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <label className="cf-points">
          <span>UCAS points up to</span>
          <input
            type="number"
            inputMode="numeric"
            min={0}
            max={999}
            placeholder="any"
            value={pointsInput}
            onChange={(e) => setPointsInput(e.target.value)}
            aria-describedby="cf-points-help"
          />
        </label>
        <label className="cf-check">
          <input type="checkbox" checked={intl} onChange={(e) => update({ intl: e.target.checked ? "" : "0" })} /> Open to international students
        </label>
      </div>
      <div className="toolbar">
        {select("level", "Level", facet(filters?.levels), "All levels")}
        {select("year", "Entry year", facet(filters?.years).map((o) => ({ ...o, label: `${o.label.replace(/ \(/, " entry (")}` })), "Any entry year")}
        {select("mode", "Study mode", facet(filters?.modes), "Any study mode")}
        {select("country", "UK country", facet(filters?.countries), "Anywhere in the UK")}
        {select("provider", "University", (filters?.providers ?? []).map((f) => ({ value: f.value, label: f.value })), "Any university")}
        <select aria-label="Which universities" value={unis} onChange={(e) => update({ partner: e.target.value === "partner" ? "1" : "", saved: e.target.value === "saved" ? "1" : "" })}>
          <option value="">All universities</option>
          <option value="partner">Partner universities only</option>
          <option value="saved">With Nepal requirements saved</option>
        </select>
        {select(
          "sort",
          "Sort by",
          [
            { value: "title", label: "Sort: course name" },
            { value: "university", label: "Sort: university" },
            { value: "points", label: "Sort: UCAS points, lowest first" },
          ],
          q ? "Sort: best match" : "Sort: course name",
        )}
        {anyFilter && (
          <button className="link-btn" onClick={() => router.replace(pathname)}>
            Clear filters
          </button>
        )}
      </div>
      <p id="cf-points-help" className="cf-help">
        With UCAS points set, only courses whose lowest listed offer is within them are shown. Most postgraduate courses list no points, so leave it empty for those.
      </p>

      {error && <div className="alert alert-error">{error}</div>}
      <div className={`table-wrap${loading && data ? " is-loading" : ""}`}>
        <table>
          <thead>
            <tr>
              <th className="cf-pick">
                <span className="sr-only">Shortlist</span>
              </th>
              <th>Course</th>
              <th>University</th>
              <th>UCAS points</th>
              <th>{checking ? "This student" : "For Nepali students"}</th>
              <th>Starts</th>
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr>
                <td colSpan={6} className="empty">
                  Loading…
                </td>
              </tr>
            ) : data.items.length === 0 ? (
              <tr>
                <td colSpan={6} className="empty">
                  No courses match. Try fewer words or clear a filter.
                </td>
              </tr>
            ) : (
              data.items.map((c) => (
                <tr key={c.id} className="clickable" onClick={() => setOpenId(c.id)}>
                  <td className="cf-pick" onClick={(e) => e.stopPropagation()}>
                    <input
                      type="checkbox"
                      checked={shortlist.has(c.id)}
                      onChange={() => shortlist.toggle(c)}
                      aria-label={`Shortlist ${c.title} at ${c.provider}`}
                    />
                  </td>
                  <td>
                    <strong>{c.title}</strong>
                    <span className="sub">
                      {[c.qualification || c.level, c.mode, c.duration].filter(Boolean).join(" · ")}
                      {!c.international && " · not open to international students"}
                    </span>
                  </td>
                  <td>
                    {c.provider}
                    <span className="sub">{[c.campus || c.town, c.country].filter(Boolean).join(" · ")}</span>
                  </td>
                  <td className={c.tariffMin == null ? "muted" : undefined}>{coursePoints(c)}</td>
                  <td>
                    {checking ? (
                      <FitBadge fit={assessFit(reqs.get(c.providerId), c.level, profile)} />
                    ) : (
                      reqSummary(reqs.get(c.providerId), c.level) || <span className="muted">Not saved</span>
                    )}
                  </td>
                  <td className="muted" style={{ whiteSpace: "nowrap" }}>
                    {courseStart(c)}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {data && data.total > 0 && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={(p) => update({ page: String(p) })} />}

      {openId && (
        <CourseDialog
          id={openId}
          reqs={reqs}
          profile={checking ? profile : null}
          picked={shortlist.has(openId)}
          onToggle={shortlist.toggle}
          onClose={() => setOpenId(null)}
          onProvider={(name) => {
            setOpenId(null);
            update({ provider: name });
          }}
        />
      )}
      {showList && <ShortlistDialog reqs={reqs} list={shortlist.list} onRemove={shortlist.remove} onClear={shortlist.clear} onClose={() => setShowList(false)} />}
    </>
  );
}

function useEscape(onClose: () => void) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);
}

function CourseDialog({
  id,
  reqs,
  profile,
  picked,
  onToggle,
  onClose,
  onProvider,
}: {
  id: string;
  reqs: Reqs;
  profile: StudentProfile | null;
  picked: boolean;
  onToggle: (c: Course) => void;
  onClose: () => void;
  onProvider: (name: string) => void;
}) {
  const [d, setD] = useState<CourseDetail | null>(null);
  const [error, setError] = useState("");
  const closeRef = useRef<HTMLButtonElement>(null);
  useEscape(onClose);
  useEffect(() => {
    closeRef.current?.focus();
    adminApi<CourseDetail>(`/courses/${encodeURIComponent(id)}`).then(setD).catch((e) => setError(e.message));
  }, [id]);

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal modal-wide cf-modal" role="dialog" aria-modal="true" aria-labelledby="cf-title" onClick={(e) => e.stopPropagation()}>
        <div className="cf-modal-head">
          <h2 id="cf-title">{d ? d.title : "Course"}</h2>
          <button ref={closeRef} className="btn btn-light btn-sm" onClick={onClose} aria-label="Close">
            Close
          </button>
        </div>
        {error && <div className="alert alert-error">{error}</div>}
        {!d && !error && <p className="muted">Loading…</p>}
        {d && (
          <>
            <p className="cf-provider">
              <button className="link-btn" onClick={() => onProvider(d.provider)} title="Show all courses at this university">
                {d.provider}
              </button>
              {d.campus && <span className="muted"> · {d.campus}</span>}
            </p>
            <dl className="detail-list cf-facts">
              <div>
                <dt>Qualification</dt>
                <dd>{d.qualificationFull || d.qualification || d.level}</dd>
              </div>
              <div>
                <dt>Level</dt>
                <dd>{d.level}</dd>
              </div>
              <div>
                <dt>Study mode</dt>
                <dd>{d.mode || "Not listed"}</dd>
              </div>
              <div>
                <dt>Duration</dt>
                <dd>{d.duration || "Not listed"}</dd>
              </div>
              <div>
                <dt>Starts</dt>
                <dd>{courseStart(d)}</dd>
              </div>
              <div>
                <dt>UCAS points</dt>
                <dd>{coursePoints(d)}</dd>
              </div>
              <div>
                <dt>Location</dt>
                <dd>{[d.campus || d.town, d.region, d.country].filter(Boolean).join(", ") || "Not listed"}</dd>
              </div>
              <div>
                <dt>International students</dt>
                <dd>{d.international ? "Can apply" : "Not listed as open to international applicants"}</dd>
              </div>
              {d.code && (
                <div>
                  <dt>UCAS course code</dt>
                  <dd>{d.code}</dd>
                </div>
              )}
              {d.subjects.length > 0 && (
                <div>
                  <dt>Subjects</dt>
                  <dd>{d.subjects.join(", ")}</dd>
                </div>
              )}
            </dl>

            <NepalSection course={d} req={reqs.get(d.providerId)} profile={profile} />

            {d.scholarships.length > 0 && (
              <>
                <h3 className="cf-h3">Scholarships for international students ({d.scholarships.length})</h3>
                <ul className="uni-sch">
                  {d.scholarships.slice(0, 6).map((sc) => (
                    <li key={sc.id}>
                      <span>
                        <strong>{sc.name}</strong>
                        {sc.deadline && <span className="sub">Apply by {formatDate(sc.deadline)}</span>}
                      </span>
                      <span className="uni-sch-value">{scholarshipValue(sc)}</span>
                    </li>
                  ))}
                </ul>
                {d.scholarships.length > 6 && (
                  <p className="cf-help-inline muted">
                    {d.scholarships.length - 6} more on the{" "}
                    <Link href={`/admin/universities/${encodeURIComponent(d.providerId)}`}>university&apos;s page</Link>.
                  </p>
                )}
              </>
            )}

            <h3 className="cf-h3">Entry requirements in the UCAS data</h3>
            {d.entry.length === 0 ? (
              <div className="cf-empty">
                {d.level === "Postgraduate" ? (
                  <p>
                    UCAS doesn&apos;t publish entry requirements for most postgraduate courses (97% in this data). Check the degree class and English
                    score the university asks for on its course page.
                  </p>
                ) : (
                  <p>This course has no entry requirements in the UCAS data. Check the course page for grades and English requirements.</p>
                )}
                <a href={ucasCourseUrl(d)} target="_blank" rel="noopener noreferrer">
                  Open the course on UCAS <Icon name="external" size={13} />
                </a>
              </div>
            ) : (
              <>
                <ul className="cf-entry">
                  {d.entry.map((e) => (
                    <li key={e.name}>
                      <strong>{e.name}</strong>
                      {e.grades ? <span className="cf-grades">{e.grades}</span> : !e.requirements && <span className="cf-accepted">Accepted; no grades listed</span>}
                      {e.requirements && <p>{e.requirements}</p>}
                    </li>
                  ))}
                </ul>
                {d.entry.every((e) => !e.requirements) && (
                  <p className="cf-help-inline muted">
                    Only {d.entry.some((e) => e.grades) ? "grades or points are" : "the accepted qualifications are"} listed for this course. English language and subject
                    requirements are on the course page.
                  </p>
                )}
              </>
            )}
            {d.notAccepted.length > 0 && (
              <details className="cf-not">
                <summary>Not accepted ({d.notAccepted.length})</summary>
                <p className="muted">{d.notAccepted.join(" · ")}</p>
              </details>
            )}
            <p className="cf-note muted">
              From UCAS data loaded {formatDate(d.importedAt)}. Confirm fees, deadlines and requirements on the official page before advising a student.
            </p>
            <div className="modal-actions">
              <a className="btn btn-light" href={ucasCourseUrl(d)} target="_blank" rel="noopener noreferrer">
                Open on UCAS <Icon name="external" size={14} />
              </a>
              <button className={`btn ${picked ? "btn-light" : "btn-primary"}`} onClick={() => onToggle(d)}>
                {picked ? "Remove from shortlist" : "Add to shortlist"}
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

function ShortlistDialog({
  reqs,
  list,
  onRemove,
  onClear,
  onClose,
}: {
  reqs: Reqs;
  list: Course[];
  onRemove: (id: string) => void; onClear: () => void; onClose: () => void }) {
  const [copied, setCopied] = useState(false);
  useEscape(onClose);
  const text = shortlistText(list, reqs);
  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  }
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal modal-wide" role="dialog" aria-modal="true" aria-labelledby="sl-title" onClick={(e) => e.stopPropagation()}>
        <h2 id="sl-title">Shortlist ({list.length})</h2>
        <p className="muted">Saved in this browser. Copy it into WhatsApp or an email to send to a student.</p>
        {list.length === 0 ? (
          <p className="muted">Nothing shortlisted yet.</p>
        ) : (
          <>
            <ul className="cf-shortlist">
              {list.map((c) => (
                <li key={c.id}>
                  <span>
                    <strong>{c.title}</strong>
                    <span className="sub">
                      {c.provider} · {c.qualification || c.level} · {coursePoints(c)} points
                    </span>
                  </span>
                  <button className="link-btn" onClick={() => onRemove(c.id)} aria-label={`Remove ${c.title}`}>
                    Remove
                  </button>
                </li>
              ))}
            </ul>
            <label className="sr-only" htmlFor="sl-text">
              Shortlist as text
            </label>
            <textarea id="sl-text" className="cf-text" readOnly value={text} rows={8} onFocus={(e) => e.currentTarget.select()} />
          </>
        )}
        <div className="modal-actions">
          {list.length > 0 && (
            <button className="btn btn-light danger" onClick={onClear}>
              Clear list
            </button>
          )}
          <button className="btn btn-light" onClick={onClose}>
            Close
          </button>
          {list.length > 0 && (
            <button className="btn btn-primary" onClick={copy}>
              {copied ? "Copied" : "Copy text"}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

function NepalSection({ course, req, profile }: { course: CourseDetail; req: UniversityRequirement | undefined; profile: StudentProfile | null }) {
  const pg = course.level === "Postgraduate";
  const editLink = (
    <Link href={`/admin/universities/${encodeURIComponent(course.providerId)}`} className="link-btn">
      {req ? "Edit" : "Add them"}
    </Link>
  );
  if (!req)
    return (
      <>
        <h3 className="cf-h3">For Nepali students</h3>
        <div className="cf-empty">
          <p>No requirements for Nepali students are saved for {course.provider} yet. {editLink}</p>
        </div>
      </>
    );
  const fit = profile ? assessFit(req, course.level, profile) : null;
  const academic = pg ? academicText(req.pgMinPercent, req.pgMinGpa) : academicText(req.ugMinPercent, req.ugMinGpa);
  const ielts = pg ? ieltsText(req.ieltsPgOverall, req.ieltsPgMin) : ieltsText(req.ieltsUgOverall, req.ieltsUgMin);
  const fee = pg ? feeRange(req.feePgMin, req.feePgMax) : feeRange(req.feeUgMin, req.feeUgMax);
  const rows: [string, string][] = [
    [pg ? "Bachelor's minimum" : "+2 minimum", academic],
    ...(!pg && req.ugFoundation ? ([["Foundation year", foundationLabels[req.ugFoundation]]] as [string, string][]) : []),
    ...(pg && req.pgThreeYearOk != null ? ([["3-year bachelor's", req.pgThreeYearOk ? "Accepted" : "Not accepted"]] as [string, string][]) : []),
    ["IELTS", ielts],
    ["English waiver", req.englishWaiver],
    ["Other tests", req.otherTests],
    ["Tuition a year", fee],
    ["Deposit", req.deposit != null ? feeRange(req.deposit, req.deposit) : ""],
    ["Intakes", req.intakes],
    ["Deadlines", req.deadlines],
    ["Scholarships", req.scholarships],
    ["Notes", req.notes],
  ];
  return (
    <>
      <h3 className="cf-h3">
        For Nepali students {req.partner && <span className="tag uni-partner">Partner</span>}
        <span className="cf-h3-link">{editLink}</span>
      </h3>
      {fit && (
        <div className={`cf-fit cf-fit-${fit.status}`}>
          <p>
            <FitBadge fit={fit} />
            <span>
              {fit.status === "meets"
                ? "The student meets the saved minimums."
                : fit.status === "below"
                  ? "The student is below a saved minimum."
                  : fit.status === "foundation"
                    ? "The student can go in through a foundation year."
                    : "Not enough to decide yet."}
            </span>
          </p>
          <ul>
            {fit.points.map((pt) => (
              <li key={pt.text} className={pt.ok === true ? "ok" : pt.ok === false ? "no" : "unknown"}>
                {pt.ok === null ? <span className="cf-q" aria-hidden="true">?</span> : <Icon name={pt.ok ? "check" : "x"} size={14} />}
                <span className="sr-only">{pt.ok === true ? "Meets: " : pt.ok === false ? "Below: " : "To check: "}</span>
                {pt.text}
              </li>
            ))}
          </ul>
        </div>
      )}
      <dl className="detail-list cf-nepal">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k}>
              <dt>{k}</dt>
              <dd>{v}</dd>
            </div>
          ))}
      </dl>
      <p className="cf-note muted">
        {req.updatedBy ? `Saved by ${req.updatedBy}` : "Taken from the university's own page"}
        {req.verifiedOn ? `, checked ${formatDate(req.verifiedOn)}` : ", not yet checked by a counsellor"}.{" "}
        {req.nepalUrl && (
          <a href={req.nepalUrl} target="_blank" rel="noopener noreferrer">
            University&apos;s page for Nepali students <Icon name="external" size={12} />
          </a>
        )}
      </p>
    </>
  );
}

function StudentCheck({ profile, onChange, onClose, saved }: { profile: StudentProfile; onChange: (p: StudentProfile) => void; onClose: () => void; saved: number }) {
  const input = (k: keyof StudentProfile, label: string, placeholder: string) => (
    <label className="cf-sc-field">
      <span>{label}</span>
      <input inputMode="decimal" value={profile[k]} placeholder={placeholder} onChange={(e) => onChange({ ...profile, [k]: e.target.value.replace(/[^\d.]/g, "") })} />
    </label>
  );
  return (
    <section className="panel cf-sc" id="cf-check" aria-label="Check a student">
      <div className="panel-head">
        <h2>Check a student</h2>
        <div className="row-actions">
          {!profileIsEmpty(profile) && (
            <button className="link-btn" onClick={() => onChange(emptyProfile)}>
              Clear
            </button>
          )}
          <button className="btn btn-light btn-sm" onClick={onClose}>
            Hide
          </button>
        </div>
      </div>
      <p className="muted cf-sc-intro">
        Enter what you know. Each course is compared with what its university asks of Nepali students: <strong>Meets</strong>,{" "}
        <strong>Below</strong>, <strong>Foundation route</strong>, or <strong>Check</strong> when something is missing.{" "}
        {saved === 0 ? (
          <>
            No university has requirements saved yet, so every course will say Check.{" "}
            <Link href="/admin/universities" className="link-btn">
              Add requirements
            </Link>
          </>
        ) : (
          `${saved} ${saved === 1 ? "university has" : "universities have"} requirements saved.`
        )}
      </p>
      <div className="cf-sc-grid">
        <fieldset>
          <legend>+2 (for undergraduate)</legend>
          {input("plus2Percent", "Percentage", "e.g. 72")}
          {input("plus2Gpa", "or GPA", "e.g. 3.2")}
        </fieldset>
        <fieldset>
          <legend>Bachelor&apos;s (for postgraduate)</legend>
          {input("bachelorPercent", "Percentage", "e.g. 65")}
          {input("bachelorGpa", "or GPA", "e.g. 3.1")}
          <label className="cf-sc-field">
            <span>Length</span>
            <select value={profile.bachelorYears} onChange={(e) => onChange({ ...profile, bachelorYears: e.target.value as StudentProfile["bachelorYears"] })}>
              <option value="">Not sure</option>
              <option value="3">3 years</option>
              <option value="4">4 years</option>
            </select>
          </label>
        </fieldset>
        <fieldset>
          <legend>IELTS</legend>
          {input("ieltsOverall", "Overall", "e.g. 6.5")}
          {input("ieltsMin", "Lowest band", "e.g. 6.0")}
        </fieldset>
      </div>
      <p className="cf-help">Kept in this browser tab only. Guidance for counsellors, not an offer decision: universities make the final call.</p>
    </section>
  );
}
