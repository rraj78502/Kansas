"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, type Permission, type Role } from "@/lib/admin";

type Draft = { id: number; name: string; description: string; permissions: string[] };
const blank: Draft = { id: 0, name: "", description: "", permissions: [] };

export default function RolesPage() {
  const { user: me } = useAdmin();
  const [roles, setRoles] = useState<Role[] | null>(null);
  const [perms, setPerms] = useState<Permission[]>([]);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState<Role | null>(null);

  const load = useCallback(() => {
    adminApi<{ items: Role[]; permissions: Permission[] }>("/roles")
      .then((r) => {
        setRoles(r.items);
        setPerms(r.permissions);
      })
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  const label = useMemo(() => Object.fromEntries(perms.map((p) => [p.key, p.label])), [perms]);
  const groups = useMemo(() => {
    const out: { name: string; items: Permission[] }[] = [];
    for (const p of perms) {
      const g = out.find((x) => x.name === p.group);
      if (g) g.items.push(p);
      else out.push({ name: p.group, items: [p] });
    }
    return out;
  }, [perms]);

  function toggle(key: string) {
    setDraft((d) => d && { ...d, permissions: d.permissions.includes(key) ? d.permissions.filter((k) => k !== key) : [...d.permissions, key] });
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!draft) return;
    setBusy(true);
    setFields({});
    setError("");
    try {
      const body = { name: draft.name, description: draft.description, permissions: draft.permissions };
      await adminApi(draft.id ? `/roles/${draft.id}` : "/roles", { method: draft.id ? "PUT" : "POST", body });
      setDraft(null);
      load();
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setFields(err.fields);
      else setError(err instanceof Error ? err.message : "Couldn't save the role.");
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!removing) return;
    setBusy(true);
    try {
      await adminApi(`/roles/${removing.id}`, { method: "DELETE" });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete the role.");
    } finally {
      setRemoving(null);
      setBusy(false);
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Roles &amp; permissions</h1>
          <p>
            A role is a set of permissions. Give each person a role on the <Link href="/admin/users">Staff</Link> page; changes apply straight away.
          </p>
        </div>
        {!draft && (
          <button className="btn btn-primary" onClick={() => { setDraft(blank); setFields({}); }}>
            New role
          </button>
        )}
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="detail-grid staff-grid">
        <div className="role-list">
          {!roles ? (
            <div className="loading">Loading…</div>
          ) : (
            roles.map((r) => (
              <section key={r.id} className="panel role-card">
                <header>
                  <h2 style={{ margin: 0 }}>{r.name}</h2>
                  {r.id === me.roleId && <span className="tag">Your role</span>}
                  <span className="muted">
                    {r.users} {r.users === 1 ? "person" : "people"}
                  </span>
                  {!r.builtIn && (
                    <div className="row-actions">
                      <button className="btn btn-light btn-sm" onClick={() => { setDraft({ id: r.id, name: r.name, description: r.description, permissions: r.permissions }); setFields({}); }}>
                        Edit
                      </button>
                      <button className="btn btn-danger btn-sm" onClick={() => setRemoving(r)} disabled={r.users > 0} title={r.users > 0 ? "Give these people another role first" : undefined}>
                        Delete
                      </button>
                    </div>
                  )}
                </header>
                {r.description && <p className="muted" style={{ margin: 0 }}>{r.description}</p>}
                <div className="role-perms">
                  {r.permissions.includes("*") ? (
                    <span className="role-tag">Everything</span>
                  ) : r.permissions.length ? (
                    r.permissions.map((p) => (
                      <span key={p} className="role-tag">
                        {label[p] ?? p}
                      </span>
                    ))
                  ) : (
                    <span className="muted">No permissions</span>
                  )}
                </div>
              </section>
            ))
          )}
        </div>
        {draft && (
          <form className="panel" onSubmit={save} noValidate>
            <h2>{draft.id ? `Edit ${draft.name || "role"}` : "New role"}</h2>
            <div className="field">
              <label htmlFor="role-name">Name</label>
              <input id="role-name" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} maxLength={40} required />
              <p className="field-error">{fields.name}</p>
            </div>
            <div className="field">
              <label htmlFor="role-desc">Description</label>
              <input id="role-desc" value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} maxLength={300} />
              <p className="field-error">{fields.description}</p>
            </div>
            {groups.map((g) => (
              <fieldset key={g.name} className="perm-group">
                <legend>{g.name}</legend>
                {g.items.map((p) => (
                  <label key={p.key} className="perm-item">
                    <input type="checkbox" checked={draft.permissions.includes(p.key)} onChange={() => toggle(p.key)} />
                    <strong>{p.label}</strong>
                    <small>{p.description}</small>
                  </label>
                ))}
              </fieldset>
            ))}
            <p className="field-error">{fields.permissions}</p>
            <div className="row-actions">
              <button className="btn btn-primary" disabled={busy}>
                {busy ? "Saving…" : "Save role"}
              </button>
              <button type="button" className="btn btn-light" onClick={() => setDraft(null)}>
                Cancel
              </button>
            </div>
          </form>
        )}
      </div>
      {removing && (
        <ConfirmDialog
          title={`Delete the ${removing.name} role?`}
          message="Nobody has this role, so nothing else changes."
          confirmLabel="Delete"
          busy={busy}
          onConfirm={remove}
          onCancel={() => setRemoving(null)}
        />
      )}
    </>
  );
}
