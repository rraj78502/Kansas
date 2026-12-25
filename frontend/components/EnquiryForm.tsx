"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, emailPattern, phonePattern, postJSON, type FieldErrors } from "@/lib/api";
import { countries, courses, visaTypes } from "@/lib/site";
import { getTracking } from "@/lib/tracking";

type Props = {
  source: "contact" | "visa";
  submitLabel?: string;
  /** Services managed in the admin; the built-in visa types when not loaded. */
  services?: string[];
};

type Status = { kind: "idle" | "sending" | "success" | "error"; message?: string };

function validate(data: Record<string, string>): FieldErrors {
  const errors: FieldErrors = {};
  if (data.name.trim().length < 2) errors.name = "Please enter your full name.";
  if (!emailPattern.test(data.email.trim())) errors.email = "Please enter a valid email address.";
  if (!phonePattern.test(data.phone.trim())) errors.phone = "Please enter a valid phone number.";
  return errors;
}

export default function EnquiryForm({ source, submitLabel = "Submit", services }: Props) {
  const serviceNames = services?.length ? services : visaTypes.map((v) => v.title);
  const params = useSearchParams();
  const [errors, setErrors] = useState<FieldErrors>({});
  const [status, setStatus] = useState<Status>({ kind: "idle" });
  const [prefill, setPrefill] = useState({ course: "", country: "", visaType: "", message: "" });

  useEffect(() => {
    const course = params.get("course") ?? "";
    const country = params.get("country") ?? "";
    const visa = params.get("visa") ?? "";
    const subject = params.get("subject") ?? "";
    setPrefill({
      course: courses.includes(course) ? course : "",
      country: countries.some((c) => c.name === country) ? country : "",
      visaType: serviceNames.includes(visa) ? visa : "",
      message: subject ? `I'm interested in: ${subject}.` : "",
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [params]);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const data = Object.fromEntries(new FormData(form)) as Record<string, string>;
    const found = validate(data);
    setErrors(found);
    if (Object.keys(found).length) {
      (form.elements.namedItem(Object.keys(found)[0]) as HTMLElement | null)?.focus();
      return;
    }
    setStatus({ kind: "sending" });
    try {
      await postJSON("/enquiries", { ...data, source, tracking: getTracking("website") });
      form.reset();
      setPrefill({ course: "", country: "", visaType: "", message: "" });
      setStatus({
        kind: "success",
        message: "Thank you! Your enquiry has been received. A counsellor will contact you within one working day.",
      });
    } catch (err) {
      const apiErr = err instanceof ApiError ? err : new ApiError("Something went wrong. Please try again.");
      setErrors(apiErr.fields);
      setStatus({ kind: "error", message: apiErr.message });
    }
  }

  const field = (name: string) => ({
    id: `${source}-${name}`,
    name,
    "aria-invalid": errors[name] ? true : undefined,
    "aria-describedby": errors[name] ? `${source}-${name}-error` : undefined,
  });
  const err = (name: string) => (
    <p className="field-error" id={`${source}-${name}-error`}>
      {errors[name]}
    </p>
  );

  return (
    <form onSubmit={onSubmit} noValidate>
      <div className="form-grid">
        <div className="field full">
          <label htmlFor={`${source}-name`}>
            Full Name <span className="req">*</span>
          </label>
          <input {...field("name")} type="text" autoComplete="name" placeholder="Your full name" required />
          {err("name")}
        </div>
        <div className="field">
          <label htmlFor={`${source}-email`}>
            Email <span className="req">*</span>
          </label>
          <input {...field("email")} type="email" autoComplete="email" placeholder="you@example.com" required />
          {err("email")}
        </div>
        <div className="field">
          <label htmlFor={`${source}-phone`}>
            Phone <span className="req">*</span>
          </label>
          <input {...field("phone")} type="tel" autoComplete="tel" placeholder="98XXXXXXXX" required />
          {err("phone")}
        </div>

        {source === "visa" ? (
          <div className="field full">
            <label htmlFor="visa-visaType">What can we help with?</label>
            <select
              {...field("visaType")}
              value={prefill.visaType}
              onChange={(e) => setPrefill((p) => ({ ...p, visaType: e.target.value }))}
            >
              <option value="">Select a service</option>
              {serviceNames.map((name) => (
                <option key={name}>{name}</option>
              ))}
            </select>
          </div>
        ) : (
          <div className="field">
            <label htmlFor="contact-course">Course</label>
            <select
              {...field("course")}
              value={prefill.course}
              onChange={(e) => setPrefill((p) => ({ ...p, course: e.target.value }))}
            >
              <option value="">Not sure yet</option>
              {courses.map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
          </div>
        )}
        <div className={`field${source === "visa" ? " full" : ""}`}>
          <label htmlFor={`${source}-country`}>Country</label>
          <select
            {...field("country")}
            value={prefill.country}
            onChange={(e) => setPrefill((p) => ({ ...p, country: e.target.value }))}
          >
            <option value="">Not sure yet</option>
            {countries.map((c) => (
              <option key={c.code}>{c.name}</option>
            ))}
          </select>
        </div>
        <div className="field full">
          <label htmlFor={`${source}-message`}>Message (optional)</label>
          <textarea
            {...field("message")}
            rows={4}
            placeholder="Tell us about your study plans"
            value={prefill.message}
            onChange={(e) => setPrefill((p) => ({ ...p, message: e.target.value }))}
          />
        </div>
        {/* Honeypot: hidden from people, bots tend to fill it in. */}
        <div aria-hidden="true" style={{ position: "absolute", left: "-10000px" }}>
          <label htmlFor={`${source}-website`}>Website</label>
          <input id={`${source}-website`} name="website" type="text" tabIndex={-1} autoComplete="off" />
        </div>
        <div className="full">
          <button type="submit" className="btn btn-primary" disabled={status.kind === "sending"}>
            {status.kind === "sending" ? "Sending…" : submitLabel}
          </button>
        </div>
      </div>
      <div
        className={`form-status${status.kind === "success" || status.kind === "error" ? ` show ${status.kind}` : ""}`}
        role="status"
        aria-live="polite"
      >
        {status.message}
      </div>
    </form>
  );
}
