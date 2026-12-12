"use client";

import { useRouter } from "next/navigation";
import { countries, courses } from "@/lib/site";

export default function SearchForm() {
  const router = useRouter();

  function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const params = new URLSearchParams();
    for (const key of ["course", "country"]) {
      const v = String(form.get(key) ?? "");
      if (v) params.set(key, v);
    }
    const qs = params.toString();
    router.push(`/contact${qs ? `?${qs}` : ""}#enquiry`);
  }

  return (
    <form className="search-card" onSubmit={onSubmit} aria-labelledby="search-title">
      <h2 id="search-title">Which country would you like to study in?</h2>
      <div className="search-row">
        <div className="select-wrap">
          <label htmlFor="course">Choose Course</label>
          <select id="course" name="course" defaultValue="">
            <option value="">Any course</option>
            {courses.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        </div>
        <div className="select-wrap">
          <label htmlFor="country">Choose Country</label>
          <select id="country" name="country" defaultValue="">
            <option value="">Any country</option>
            {countries.map((c) => (
              <option key={c.code}>{c.name}</option>
            ))}
          </select>
        </div>
        <button type="submit" className="btn btn-primary">
          Find My Course
        </button>
      </div>
    </form>
  );
}
