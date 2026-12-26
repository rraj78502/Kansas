"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, amounts, can, formatDay, partnerKindLabels, type Partner } from "@/lib/admin";

export default function PartnersPage() {
  const { user } = useAdmin();
  const router = useRouter();
  const manage = can(user, "partners.manage");
  const money = can(user, "partners.manage|invoices.manage");
  const [q, setQ] = useState("");
  const [all, setAll] = useState(false);
  const [items, setItems] = useState<Partner[] | null>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState("");
  const [kind, setKind] = useState("university");
  const [country, setCountry] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});

  useEffect(() => {
    const t = setTimeout(
      () =>
        adminApi<{ items: Partner[] }>(`/partners?q=${encodeURIComponent(q)}&all=${all ? 1 : 0}`)
          .then((d) => setItems(d.items))
          .catch((e) => setError(e.message)),
      200,
    );
    return () => clearTimeout(t);
  }, [q, all]);

  const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
  const soon = new Date(Date.now() + 60 * 86400e3).toISOString().slice(0, 10);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Partners</h1>
          <p>Universities, colleges and aggregators Kansas works with: contacts, agreements and commission.</p>
        </div>
        {manage && (
          <button className="btn btn-primary" onClick={() => setAdding(true)}>
            Add partner
          </button>
        )}
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {adding && (
        <form
          className="panel"
          onSubmit={async (e) => {
            e.preventDefault();
            setFields({});
            try {
              const p = await adminApi<Partner>("/partners", { method: "POST", body: { name, kind, country, active: true, contacts: [] } });
              router.push(`/admin/partners/${p.id}`);
            } catch (err) {
              if (err instanceof AdminApiError) setFields(err.fields);
              setError(err instanceof Error ? err.message : "Couldn't save.");
            }
          }}
        >
          <div className="form-row">
            <div className="field">
              <label htmlFor="pn">Name</label>
              <input id="pn" value={name} onChange={(e) => setName(e.target.value)} autoFocus />
              {fields.name && <span className="field-error">{fields.name}</span>}
            </div>
            <div className="field">
              <label htmlFor="pk">Kind</label>
              <select id="pk" value={kind} onChange={(e) => setKind(e.target.value)}>
                {Object.entries(partnerKindLabels).map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </div>
            <div className="field">
              <label htmlFor="pc">Country</label>
              <input id="pc" value={country} onChange={(e) => setCountry(e.target.value)} />
            </div>
          </div>
          <div style={{ display: "flex", gap: "0.5rem" }}>
            <button className="btn btn-primary">Add and open</button>
            <button type="button" className="btn btn-light" onClick={() => setAdding(false)}>
              Cancel
            </button>
          </div>
        </form>
      )}
      <div className="toolbar">
        <input type="search" placeholder="Search name or country" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search partners" />
        <label className="check-row">
          <input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> Include inactive
        </label>
      </div>
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Partner</th>
              <th>Country</th>
              <th>Agreement</th>
              <th className="num">Applications</th>
              {money && <th>Owed to Kansas</th>}
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr>
                <td colSpan={5} className="empty">
                  Loading…
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={5} className="empty">
                  No partners yet.
                </td>
              </tr>
            ) : (
              items.map((p) => (
                <tr key={p.id} className={p.active ? undefined : "dp-past"}>
                  <td>
                    <Link href={`/admin/partners/${p.id}`}>
                      <strong>{p.name}</strong>
                    </Link>
                    <span className="sub">{partnerKindLabels[p.kind] ?? p.kind}</span>
                  </td>
                  <td>{[p.city, p.country].filter(Boolean).join(", ")}</td>
                  <td>
                    {p.agreementEnd ? (
                      <span className={p.agreementEnd < today ? "pill-warn" : p.agreementEnd < soon ? "pill-warn" : undefined}>
                        {p.agreementEnd < today ? "Ended " : "Until "}
                        {formatDay(p.agreementEnd)}
                      </span>
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>
                  <td className="num">{p.applications}</td>
                  {money && <td>{amounts(p.outstanding)}</td>}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}
