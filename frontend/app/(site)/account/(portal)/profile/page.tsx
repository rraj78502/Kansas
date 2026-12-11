"use client";

import { useState } from "react";
import { useAccount } from "@/components/account/AccountProvider";
import PhoneField from "@/components/account/PhoneField";
import {
  destinations,
  normalizePhone,
  phoneError,
  studentApi,
  StudentApiError,
  studyLevels,
  type StudentAccount,
} from "@/lib/student";

export default function ProfilePage() {
  const { student, setStudent } = useAccount();
  const [form, setForm] = useState(() => ({
    name: student!.name,
    phone: student!.phone,
    destination: student!.destination,
    studyLevel: student!.studyLevel,
    course: student!.course,
    university: student!.university,
    intake: student!.intake,
  }));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const set =
    (k: keyof typeof form) =>
    (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
      setForm({ ...form, [k]: e.target.value });

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const phone = normalizePhone(form.phone);
    if (!phone) {
      setErrors({ ...errors, phone: phoneError });
      return;
    }
    setBusy(true);
    setStatus("");
    try {
      const d = await studentApi<{ student: StudentAccount }>("/me", {
        method: "PUT",
        body: { ...form, phone },
      });
      setForm((f) => ({ ...f, phone: d.student.phone }));
      setStudent(d.student);
      setErrors({});
      setStatus("Saved.");
    } catch (err) {
      if (err instanceof StudentApiError) {
        setErrors(err.fields);
        setStatus(err.message);
      }
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    setBusy(true);
    try {
      await studentApi("/me", { method: "DELETE" });
      window.location.assign("/");
    } catch (err) {
      setStatus(
        err instanceof Error ? err.message : "Couldn't delete your account.",
      );
      setBusy(false);
    }
  }

  const field = (k: keyof typeof form, label: string, hint?: string) => (
    <label>
      {label}
      <input
        value={form[k]}
        onChange={set(k)}
        aria-invalid={!!errors[k]}
        maxLength={120}
      />
      {hint && <small>{hint}</small>}
      {errors[k] && <span className="field-error">{errors[k]}</span>}
    </label>
  );

  return (
    <div className="account-narrow">
      <h1>Your profile</h1>
      <p className="muted-text">
        Interview feedback uses these details to check your answers are
        consistent with your plans. Only you and our counsellors can see them.
      </p>
      <form className="account-form" onSubmit={save}>
        {field("name", "Full name")}
        <label>
          Email
          <input value={student!.email} disabled />
          <small>
            {student!.hasGoogle
              ? "From your Google account."
              : "The email you signed up with."}
          </small>
        </label>
        <PhoneField
          value={form.phone}
          onChange={(phone) => setForm({ ...form, phone })}
          error={errors.phone}
          onError={(m) => setErrors({ ...errors, phone: m })}
        />
        <label>
          Where do you want to study?
          <select value={form.destination} onChange={set("destination")}>
            <option value="">Not decided</option>
            {destinations.map((d) => (
              <option key={d.code} value={d.code}>
                {d.name}
              </option>
            ))}
          </select>
          {errors.destination && (
            <span className="field-error">{errors.destination}</span>
          )}
        </label>
        <label>
          Study level
          <select value={form.studyLevel} onChange={set("studyLevel")}>
            <option value="">Not decided</option>
            {studyLevels.map((l) => (
              <option key={l.key} value={l.key}>
                {l.label}
              </option>
            ))}
          </select>
        </label>
        {field("course", "Course", "e.g. MSc Data Science")}
        {field(
          "university",
          "University",
          "If you have an offer or a first choice",
        )}
        {field("intake", "Intake", "e.g. September 2027")}
        <div className="form-actions">
          <button className="btn btn-primary" disabled={busy}>
            {busy ? "Saving…" : "Save profile"}
          </button>
          {status && <span role="status">{status}</span>}
        </div>
      </form>

      {!student!.impersonatedBy && (
        <div className="danger-zone">
          <h2>Delete account</h2>
          <p>
            This deletes your profile, practice sessions, chats and checklist
            from our system. Enquiries you sent stay with our counsellors.
          </p>
          {confirmDelete ? (
            <div className="form-actions">
              <button
                className="btn btn-danger"
                onClick={remove}
                disabled={busy}
              >
                Yes, delete everything
              </button>
              <button
                className="btn btn-light"
                onClick={() => setConfirmDelete(false)}
              >
                Cancel
              </button>
            </div>
          ) : (
            <button
              className="btn btn-light"
              onClick={() => setConfirmDelete(true)}
            >
              Delete my account
            </button>
          )}
        </div>
      )}
    </div>
  );
}
