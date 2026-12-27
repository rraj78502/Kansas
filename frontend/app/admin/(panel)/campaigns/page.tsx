"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { adminApi, campaignStatusLabels, formatDateTime, type Campaign } from "@/lib/admin";

export default function CampaignsPage() {
  const router = useRouter();
  const [data, setData] = useState<{ campaigns: Campaign[]; email: boolean; sms: boolean } | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<{ campaigns: Campaign[]; email: boolean; sms: boolean }>("/campaigns")
      .then(setData)
      .catch((e) => setError(e.message));
  }, []);

  async function create() {
    try {
      const c = await adminApi<Campaign>("/campaigns", { method: "POST", body: { name: "New campaign", channel: "email", audience: { kind: "enquiries" }, subject: "", body: "" } });
      router.push(`/admin/campaigns/${c.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't create.");
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Campaigns</h1>
          <p>One email or SMS to a group of students: an intake opening, an education fair, a deadline. Everyone can unsubscribe.</p>
        </div>
        <div className="vp-actions">
          <Link className="btn btn-light" href="/admin/campaigns/opt-outs">
            Do-not-contact list
          </Link>
          <button className="btn btn-primary" onClick={create}>
            New campaign
          </button>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {data && (!data.email || !data.sms) && (
        <div className="alert alert-warn">
          {!data.email && !data.sms ? "Email and SMS are" : !data.email ? "Email is" : "SMS is"} not set up on the server yet. A campaign can be sent now; it waits and goes out once it is set up.
        </div>
      )}
      {!data ? (
        <p className="muted">Loading…</p>
      ) : data.campaigns.length === 0 ? (
        <section className="panel">
          <p className="muted">No campaigns yet.</p>
        </section>
      ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Campaign</th>
                  <th>Type</th>
                  <th>Status</th>
                  <th>Sent</th>
                  <th>Unsubscribed</th>
                  <th>When</th>
                </tr>
              </thead>
              <tbody>
                {data.campaigns.map((c) => (
                  <tr key={c.id}>
                    <td>
                      <Link href={`/admin/campaigns/${c.id}`}>{c.name}</Link>
                    </td>
                    <td>{c.channel === "sms" ? "SMS" : "Email"}</td>
                    <td>
                      <span className={`cp-status cp-status-${c.status}`}>{campaignStatusLabels[c.status]}</span>
                    </td>
                    <td>{c.status === "draft" ? "—" : `${c.counts.sent} of ${c.counts.total}`}</td>
                    <td>{c.status === "draft" ? "—" : c.counts.unsubscribed}</td>
                    <td className="muted">{formatDateTime(c.startedAt ?? c.updatedAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
      )}
    </>
  );
}
