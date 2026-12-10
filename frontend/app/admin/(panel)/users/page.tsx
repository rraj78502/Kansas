"use client";

import { useCallback, useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import SetPasswordDialog from "@/components/admin/SetPasswordDialog";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, formatDate, formatDateTime, type AdminUser } from "@/lib/admin";

export default function UsersPage() {
  const { user: me } = useAdmin();
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [error, setError] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [created, setCreated] = useState("");
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState<AdminUser | null>(null);
  const [resetting, setResetting] = useState<AdminUser | null>(null);

  const load = useCallback(() => {
    adminApi<{ items: AdminUser[] }>("/users")
      .then((r) => setUsers(r.items))
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function add(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const body = Object.fromEntries(new FormData(form));
    setBusy(true);
    setFields({});
    setCreated("");
    setError("");
    try {
      const u = await adminApi<AdminUser>("/users", { method: "POST", body });
      form.reset();
      setCreated(`${u.name} can now sign in with ${u.email}.`);
      load();
    } catch (err) {
      if (err instanceof AdminApiError) {
        setFields(err.fields);
        if (!Object.keys(err.fields).length) setError(err.message);
      }
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!removing) return;
    setBusy(true);
    try {
      await adminApi(`/users/${removing.id}`, { method: "DELETE" });
      setRemoving(null);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete.");
      setRemoving(null);
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Admin users</h1>
          <p>Staff who can sign in to this panel. Every admin has full access. To change your own password, use My account.</p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="detail-grid">
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Last sign-in</th>
                <th>Added</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {!users ? (
                <tr>
                  <td colSpan={4} className="empty">
                    Loading…
                  </td>
                </tr>
              ) : (
                users.map((u) => (
                  <tr key={u.id}>
                    <td>
                      <strong>{u.name}</strong> {u.id === me.id && <span className="tag">You</span>}
                      <span className="sub">{u.email}</span>
                    </td>
                    <td className="muted">{u.lastLoginAt ? formatDateTime(u.lastLoginAt) : "Never"}</td>
                    <td className="muted">{formatDate(u.createdAt)}</td>
                    <td className="num">
                      {u.id !== me.id && (
                        <div className="row-actions">
                          <button className="btn btn-light btn-sm" onClick={() => setResetting(u)}>
                            Set password
                          </button>
                          <button className="btn btn-danger btn-sm" onClick={() => setRemoving(u)}>
                            Remove
                          </button>
                        </div>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <form className="panel" onSubmit={add} noValidate>
          <h2>Add an admin</h2>
          {created && <div className="alert alert-ok">{created}</div>}
          <div className="field">
            <label htmlFor="name">Name</label>
            <input id="name" name="name" autoComplete="off" required />
            <p className="field-error">{fields.name}</p>
          </div>
          <div className="field">
            <label htmlFor="new-email">Email</label>
            <input id="new-email" name="email" type="email" autoComplete="off" required />
            <p className="field-error">{fields.email}</p>
          </div>
          <div className="field">
            <label htmlFor="new-password">Temporary password</label>
            <input id="new-password" name="password" type="password" autoComplete="new-password" minLength={10} required />
            <p className="field-error">{fields.password || "At least 10 characters. Share it privately; they can change it under My account."}</p>
          </div>
          <button className="btn btn-primary" disabled={busy}>
            {busy ? "Adding…" : "Add admin"}
          </button>
        </form>
      </div>
      {resetting && (
        <SetPasswordDialog path={`/users/${resetting.id}/password`} name={resetting.name} email={resetting.email} onClose={() => setResetting(null)} />
      )}
      {removing && (
        <ConfirmDialog
          title="Remove admin?"
          message={`${removing.name} (${removing.email}) will be signed out and can no longer access the admin panel.`}
          confirmLabel="Remove"
          busy={busy}
          onConfirm={remove}
          onCancel={() => setRemoving(null)}
        />
      )}
    </>
  );
}
