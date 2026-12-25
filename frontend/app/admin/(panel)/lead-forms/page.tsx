"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import { adminApi, formatDate } from "@/lib/admin";
import type { LeadForm } from "@/lib/forms";

export default function LeadFormsPage() {
  const router = useRouter();
  const [forms, setForms] = useState<LeadForm[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState<LeadForm | null>(null);

  const load = useCallback(() => {
    adminApi<{ items: LeadForm[] }>("/forms")
      .then((r) => setForms(r.items))
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function toggle(f: LeadForm) {
    setError("");
    try {
      await adminApi(`/forms/${f.id}`, { method: "PUT", body: { ...f, active: !f.active } });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't change the form.");
    }
  }

  async function duplicate(f: LeadForm) {
    setError("");
    try {
      const r = await adminApi<{ form: LeadForm }>(`/forms/${f.id}/duplicate`, { method: "POST", body: {} });
      router.push(`/admin/lead-forms/${r.form.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't copy the form.");
    }
  }

  async function remove() {
    if (!removing) return;
    setBusy(true);
    try {
      await adminApi(`/forms/${removing.id}`, { method: "DELETE" });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete the form.");
    } finally {
      setRemoving(null);
      setBusy(false);
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Lead forms</h1>
          <p>Forms you can share as a link, a QR code or on another website. Every reply arrives in Enquiries, with where it came from.</p>
        </div>
        <Link className="btn btn-primary" href="/admin/lead-forms/new">
          New form
        </Link>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Form</th>
              <th>Link</th>
              <th>Leads</th>
              <th>Last 30 days</th>
              <th>Last lead</th>
              <th>Status</th>
              <th aria-label="Actions" />
            </tr>
          </thead>
          <tbody>
            {!forms ? (
              <tr>
                <td colSpan={7} className="empty">
                  Loading…
                </td>
              </tr>
            ) : forms.length === 0 ? (
              <tr>
                <td colSpan={7} className="empty">
                  No forms yet. Create one to start collecting leads.
                </td>
              </tr>
            ) : (
              forms.map((f) => (
                <tr key={f.id}>
                  <td>
                    <Link href={`/admin/lead-forms/${f.id}`}>
                      <strong>{f.name}</strong>
                    </Link>
                    <span className="sub">{f.fields.length} questions</span>
                  </td>
                  <td>
                    <code>/f/{f.slug}</code>
                  </td>
                  <td>
                    {f.leads > 0 ? <Link href={`/admin/enquiries?form=${f.id}`}>{f.leads}</Link> : <span className="muted">0</span>}
                  </td>
                  <td>{f.leads30}</td>
                  <td>{f.lastLeadAt ? formatDate(f.lastLeadAt) : <span className="muted">—</span>}</td>
                  <td>
                    <button
                      className={`lf-toggle${f.active ? " on" : ""}`}
                      role="switch"
                      aria-checked={f.active}
                      aria-label={`${f.name}: ${f.active ? "on" : "off"}`}
                      onClick={() => toggle(f)}
                    >
                      <span />
                      {f.active ? "On" : "Off"}
                    </button>
                  </td>
                  <td>
                    <div className="row-actions">
                      <Link className="btn btn-light btn-sm" href={`/admin/lead-forms/${f.id}`}>
                        Edit &amp; share
                      </Link>
                      <button className="btn btn-light btn-sm" onClick={() => duplicate(f)} title="Make a copy">
                        Copy
                      </button>
                      <button
                        className="btn btn-danger btn-sm"
                        onClick={() => setRemoving(f)}
                        disabled={f.leads > 0}
                        title={f.leads > 0 ? "This form has leads: switch it off instead" : undefined}
                      >
                        Delete
                      </button>
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      <p className="muted" style={{ marginTop: "1rem" }}>
        <Icon name="help" size={14} /> A form that is <strong>Off</strong> shows &ldquo;not found&rdquo; to visitors. Its leads stay in Enquiries.
      </p>
      {removing && (
        <ConfirmDialog
          title={`Delete “${removing.name}”?`}
          message="Nobody has filled in this form yet, so no leads are lost. Its link and QR code will stop working."
          confirmLabel="Delete"
          busy={busy}
          onConfirm={remove}
          onCancel={() => setRemoving(null)}
        />
      )}
    </>
  );
}
