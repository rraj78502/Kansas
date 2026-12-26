"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import StatusBadge from "@/components/admin/StatusBadge";
import InterestsPanel from "@/components/admin/interests/InterestsPanel";
import { TasksPanel } from "@/components/admin/tasks/Tasks";
import VisitsPanel from "@/components/admin/checkins/VisitsPanel";
import { MessagesPanel } from "@/components/admin/messages/Messages";
import { useAdmin } from "@/components/admin/AdminShell";
import Icon from "@/components/Icon";
import { AdminApiError, adminApi, can, formatDateTime, sourceLabel, statuses, type Enquiry } from "@/lib/admin";

export default function EnquiryDetailPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { refreshCounts, user } = useAdmin();
  const [enquiry, setEnquiry] = useState<Enquiry | null>(null);
  const [status, setStatus] = useState("");
  const [notes, setNotes] = useState("");
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [saving, setSaving] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [erasing, setErasing] = useState(false);

  const loadEnquiry = () =>
    adminApi<Enquiry>(`/enquiries/${id}`)
      .then((e) => {
        setEnquiry(e);
        setStatus(e.status);
        setNotes(e.notes);
      })
      .catch((e) => setError(e instanceof AdminApiError && e.status === 404 ? "This enquiry doesn't exist or was deleted." : e.message));
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => void loadEnquiry(), [id]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setSaved(false);
    setError("");
    try {
      const updated = await adminApi<Enquiry>(`/enquiries/${id}`, { method: "PATCH", body: { status, notes } });
      setEnquiry(updated);
      setSaved(true);
      refreshCounts();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  async function remove() {
    setDeleting(true);
    try {
      await adminApi(erasing ? `/enquiries/${id}/person` : `/enquiries/${id}`, { method: "DELETE" });
      refreshCounts();
      router.replace("/admin/enquiries");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't delete.");
      setDeleting(false);
      setConfirming(false);
      setErasing(false);
    }
  }

  const back = (
    <Link href="/admin/enquiries" className="back-link">
      <Icon name="arrowLeft" size={16} /> All enquiries
    </Link>
  );

  if (error && !enquiry)
    return (
      <>
        {back}
        <div className="alert alert-error">{error}</div>
      </>
    );
  if (!enquiry) return <div className="loading">Loading…</div>;

  const dirty = status !== enquiry.status || notes !== enquiry.notes;
  const wa = enquiry.phone.replace(/[^\d]/g, "");

  return (
    <>
      {back}
      <div className="admin-head">
        <div>
          <h1>{enquiry.name || enquiry.email}</h1>
          <p>
            {enquiry.formName || sourceLabel(enquiry.source)} · received {formatDateTime(enquiry.createdAt)}
          </p>
        </div>
        <StatusBadge status={enquiry.status} />
      </div>

      <InterestsPanel enquiryId={enquiry.id} onConverted={loadEnquiry} />
      {can(user, "tasks.use|tasks.all") && <TasksPanel enquiryId={enquiry.id} />}
      {can(user, "messages.send") && <MessagesPanel enquiryId={enquiry.id} email={enquiry.email} phone={enquiry.phone} />}
      {can(user, "checkins.manage") && <VisitsPanel enquiryId={enquiry.id} />}

      <div className="detail-grid">
        <section className="panel">
          <h2>Details</h2>
          <dl className="dl">
            <dt>Email</dt>
            <dd>
              {enquiry.email ? <a href={`mailto:${enquiry.email}`}>{enquiry.email}</a> : <span className="muted">Not given</span>}
            </dd>
            <dt>Phone</dt>
            <dd>
              <a href={`tel:${enquiry.phone.replace(/\s/g, "")}`}>{enquiry.phone}</a>
              {wa.length >= 10 && (
                <>
                  {" · "}
                  <a href={`https://wa.me/${wa.length === 10 ? `977${wa}` : wa}`} target="_blank" rel="noopener noreferrer">
                    WhatsApp
                  </a>
                </>
              )}
            </dd>
            <dt>Country</dt>
            <dd>{enquiry.country || <span className="muted">Not specified</span>}</dd>
            {enquiry.source === "visa" ? (
              <>
                <dt>Visa type</dt>
                <dd>{enquiry.visaType || <span className="muted">Not specified</span>}</dd>
              </>
            ) : (
              <>
                <dt>Course</dt>
                <dd>{enquiry.course || <span className="muted">Not specified</span>}</dd>
              </>
            )}
            <dt>Last updated</dt>
            <dd>{formatDateTime(enquiry.updatedAt)}</dd>
          </dl>
          {enquiry.details?.length > 0 && (
            <>
              <h2 style={{ marginTop: "1.5rem" }}>{enquiry.source === "visa-check" ? "Visa check answers" : "More details"}</h2>
              <dl className="dl">
                {enquiry.details.map((d) => (
                  <div key={d.label} style={{ display: "contents" }}>
                    <dt>{d.label}</dt>
                    <dd>{d.value || <span className="muted">Not given</span>}</dd>
                  </div>
                ))}
              </dl>
            </>
          )}
          <h2 style={{ marginTop: "1.5rem" }}>Where this lead came from</h2>
          <dl className="dl">
            <dt>Form</dt>
            <dd>
              {enquiry.formId ? <Link href={`/admin/lead-forms/${enquiry.formId}`}>{enquiry.formName}</Link> : sourceLabel(enquiry.source)}
              {enquiry.channel && <span className="muted"> · {{ qr: "QR code", embed: "embedded on another site", link: "form link", website: "our website" }[enquiry.channel] ?? enquiry.channel}</span>}
            </dd>
            <dt>Source tag</dt>
            <dd>
              {enquiry.campaign ? <Link href={`/admin/enquiries?campaign=${encodeURIComponent(enquiry.campaign)}`}>{enquiry.campaign}</Link> : <span className="muted">None</span>}
            </dd>
            {(enquiry.utmSource || enquiry.utmMedium || enquiry.utmCampaign) && (
              <>
                <dt>Ad tags (UTM)</dt>
                <dd>{[enquiry.utmSource, enquiry.utmMedium, enquiry.utmCampaign].filter(Boolean).join(" · ")}</dd>
              </>
            )}
            <dt>Came from site</dt>
            <dd>{enquiry.referrerHost || <span className="muted">Direct, or not known</span>}</dd>
            {enquiry.landingPath && (
              <>
                <dt>First page seen</dt>
                <dd>
                  <code>{enquiry.landingPath}</code>
                </dd>
              </>
            )}
          </dl>
          {(enquiry.message || (enquiry.source !== "visa-check" && enquiry.source !== "popup" && enquiry.source !== "form")) && (
            <>
              <h2 style={{ marginTop: "1.5rem" }}>Message</h2>
              {enquiry.message ? <p className="message-box">{enquiry.message}</p> : <p className="muted">No message.</p>}
            </>
          )}
        </section>

        <div>
          <form className="panel" onSubmit={save}>
            <h2>Follow-up</h2>
            {error && <div className="alert alert-error">{error}</div>}
            <div className="field">
              <label htmlFor="status">Status</label>
              <select id="status" value={status} onChange={(e) => (setStatus(e.target.value), setSaved(false))}>
                {statuses.map((s) => (
                  <option key={s.value} value={s.value}>
                    {s.label}
                  </option>
                ))}
              </select>
            </div>
            <div className="field">
              <label htmlFor="notes">Internal notes</label>
              <textarea
                id="notes"
                rows={6}
                value={notes}
                placeholder="Calls made, documents requested, next steps…"
                onChange={(e) => (setNotes(e.target.value), setSaved(false))}
              />
            </div>
            <div style={{ display: "flex", alignItems: "center", gap: "0.75rem" }}>
              <button className="btn btn-primary" disabled={saving || !dirty}>
                {saving ? "Saving…" : "Save changes"}
              </button>
              {saved && !dirty && <span className="saved-note">Saved</span>}
            </div>
          </form>
          <section className="panel">
            <h2>Danger zone</h2>
            <p className="muted">Permanently delete this enquiry and its notes. What the person wants stays with their other enquiries.</p>
            <button className="btn btn-danger" onClick={() => setConfirming(true)}>
              Delete enquiry
            </button>
            {can(user, "staff.manage") && (
              <>
                <p className="muted" style={{ marginTop: "1rem" }}>
                  When someone asks you to delete their data: removes all their enquiries, interests and applications.
                </p>
                <button className="btn btn-danger" onClick={() => (setErasing(true), setConfirming(true))}>
                  Delete all their data
                </button>
              </>
            )}
          </section>
        </div>
      </div>

      {confirming && (
        <ConfirmDialog
          title={erasing ? "Delete all of this person's data?" : "Delete this enquiry?"}
          message={
            erasing
              ? `Every enquiry, interest and application of ${enquiry.name || enquiry.email} (matched by their email, or phone when there is no email) will be removed permanently. This can't be undone.`
              : `${enquiry.name || enquiry.email}'s enquiry and your notes will be removed permanently. This can't be undone.`
          }
          busy={deleting}
          onConfirm={remove}
          onCancel={() => (setConfirming(false), setErasing(false))}
        />
      )}
    </>
  );
}
