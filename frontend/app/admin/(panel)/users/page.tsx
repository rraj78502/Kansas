"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import SetPasswordDialog from "@/components/admin/SetPasswordDialog";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, formatDateTime, type AdminUser, type Role } from "@/lib/admin";

export default function UsersPage() {
  const { user: me } = useAdmin();
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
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
    adminApi<{ items: Role[] }>("/roles")
      .then((r) => setRoles(r.items))
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function changeRole(u: AdminUser, roleId: number) {
    setError("");
    try {
      await adminApi(`/users/${u.id}/role`, { method: "PUT", body: { roleId } });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't change the role.");
    }
  }

  async function add(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const d = Object.fromEntries(new FormData(form)) as Record<string, string>;
    const body = { ...d, roleId: Number(d.roleId) || 0 };
    setBusy(true);
    setFields({});
    setCreated("");
    setError("");
    try {
      const u = await adminApi<AdminUser>("/users", { method: "POST", body });
      form.reset();
      setCreated(`${u.name} can now sign in with ${u.email} as ${u.role}. They'll be asked to choose their own password the first time.`);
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
          <h1>Staff</h1>
          <p>
            People who can sign in to this panel. Each person&apos;s role decides what they can see and do; see{" "}
            <Link href="/admin/roles">Roles &amp; permissions</Link>. To change your own password, use My account.
          </p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="detail-grid staff-grid">
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Role</th>
                <th>Last sign-in</th>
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
                      {u.mustChangePassword && <span className="sub">Hasn&apos;t chosen their own password yet</span>}
                    </td>
                    <td>
                      {u.id === me.id || !roles.length ? (
                        <span className="role-tag">{u.role}</span>
                      ) : (
                        <select className="role-select" aria-label={`Role for ${u.name}`} value={u.roleId} onChange={(e) => changeRole(u, Number(e.target.value))}>
                          {roles.map((r) => (
                            <option key={r.id} value={r.id}>
                              {r.name}
                            </option>
                          ))}
                        </select>
                      )}
                    </td>
                    <td className="muted">{u.lastLoginAt ? formatDateTime(u.lastLoginAt) : "Never"}</td>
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
          <h2>Add a staff member</h2>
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
            <label htmlFor="new-role">Role</label>
            <select id="new-role" name="roleId" required defaultValue="">
              <option value="" disabled>
                Choose a role…
              </option>
              {roles.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
            <p className="field-error">{fields.roleId || "Decides what they can see and do. You can change it later."}</p>
          </div>
          <div className="field">
            <label htmlFor="new-password">Temporary password</label>
            <input id="new-password" name="password" type="password" autoComplete="new-password" minLength={10} required />
            <p className="field-error">{fields.password || "At least 10 characters. Share it privately; they must change it the first time they sign in."}</p>
          </div>
          <button className="btn btn-primary" disabled={busy}>
            {busy ? "Adding…" : "Add staff member"}
          </button>
        </form>
      </div>
      {resetting && (
        <SetPasswordDialog path={`/users/${resetting.id}/password`} name={resetting.name} email={resetting.email} onClose={() => setResetting(null)} />
      )}
      {removing && (
        <ConfirmDialog
          title="Remove staff member?"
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
