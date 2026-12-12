"use client";

import { studentApi, type StudentAccount } from "@/lib/student";
import Icon from "../Icon";

/** Shown while a staff member is signed in as a student. */
export default function ImpersonateBar({ student }: { student: StudentAccount | null | undefined }) {
  if (!student?.impersonatedBy) return null;
  async function stop() {
    await studentApi("/logout", { method: "POST", body: {}, quiet: true }).catch(() => {});
    window.location.assign(`/admin/student-accounts/${student?.id ?? ""}`);
  }
  return (
    <div className="impersonate-bar" role="status">
      <div className="container">
        <span>
          <Icon name="key" size={16} /> You&apos;re signed in as <strong>{student.name || student.email}</strong> ({student.email}). Anything you
          change is saved to their account.
        </span>
        <button className="btn btn-light" onClick={stop}>
          Back to admin
        </button>
      </div>
    </div>
  );
}
