"use client";

import { useEffect, useState } from "react";
import { adminApi, formatDay, visitReasonLabels, type OfficeVisit } from "@/lib/admin";

const statusText: Record<OfficeVisit["status"], string> = { waiting: "Waiting now", with_staff: "With staff now", done: "Seen", left: "Left without being seen" };

/** The person's office visits, newest first. Hidden when they've never visited. */
export default function VisitsPanel({ enquiryId }: { enquiryId: number }) {
  const [visits, setVisits] = useState<OfficeVisit[] | null>(null);
  useEffect(() => {
    adminApi<{ visits: OfficeVisit[] }>(`/check-ins?enquiry=${enquiryId}`)
      .then((d) => setVisits(d.visits))
      .catch(() => setVisits([]));
  }, [enquiryId]);
  if (!visits || visits.length === 0) return null;
  return (
    <section className="panel" id="visits">
      <h2>Office visits ({visits.length})</h2>
      <ul className="vp-list vp-plain">
        {visits.map((v) => (
          <li key={v.id}>
            <strong>{formatDay(v.day)}</strong> · {visitReasonLabels[v.reason] ?? v.reason} · {statusText[v.status]}
            {v.assignedName && ` by ${v.assignedName}`}
            {(v.note || v.outcome) && <small className="sub">{[v.note && `“${v.note}”`, v.outcome].filter(Boolean).join(" · ")}</small>}
          </li>
        ))}
      </ul>
    </section>
  );
}
