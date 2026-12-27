"use client";

import { useState } from "react";
import ChangePasswordForm from "@/components/admin/ChangePasswordForm";
import { useAdmin } from "@/components/admin/AdminShell";
import { adminApi, can } from "@/lib/admin";

export default function AccountPage() {
  const { user } = useAdmin();
  return (
    <>
      <div className="admin-head">
        <div>
          <h1>My account</h1>
          <p>
            Signed in as {user.name} ({user.email}) · Role: <strong>{user.role}</strong>
          </p>
        </div>
      </div>
      {can(user, "reports.view") && <WeeklySummary initial={user.weeklySummary} />}
      <ChangePasswordForm />
    </>
  );
}

function WeeklySummary({ initial }: { initial: boolean }) {
  const [on, setOn] = useState(initial);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const change = async (next: boolean) => {
    setMsg(null);
    setOn(next);
    try {
      await adminApi("/auth/weekly-summary", { method: "PUT", body: { on: next } });
      setMsg({ ok: true, text: next ? "You'll get the weekly summary every Sunday morning." : "You won't get the weekly summary." });
    } catch (e) {
      setOn(!next);
      setMsg({ ok: false, text: e instanceof Error ? e.message : "Couldn't save." });
    }
  };
  return (
    <div className="panel">
      <div className="panel-head">
        <h2>Weekly summary email</h2>
      </div>
      <p className="panel-desc">
        Every Sunday morning: last week&apos;s leads, applications, visa decisions and what is overdue, with counts only. Preview it on the Reports
        page.
      </p>
      {msg && <div className={`alert ${msg.ok ? "alert-ok" : "alert-error"}`}>{msg.text}</div>}
      <label className="rp-check">
        <input type="checkbox" checked={on} onChange={(e) => change(e.target.checked)} /> Send me the weekly summary
      </label>
    </div>
  );
}
