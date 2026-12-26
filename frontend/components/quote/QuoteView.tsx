"use client";

import { useState } from "react";
import Icon from "@/components/Icon";
import { amount, longDay, longMonth, npr, nprShort, type PublicQuote, type QuotePage } from "@/lib/quotes";

type Respond = (token: string, response: "accepted" | "declined" | "question", note: string) => Promise<void>;

/** A quote as the lead sees it: the option they were sent, then their other open options side by side. */
export default function QuoteView({ page, onRespond }: { page: QuotePage; onRespond?: Respond }) {
  const { quote, others, firstName, counsellor, contact } = page;
  const options = quote.status === "withdrawn" ? [quote] : [quote, ...others];
  const priced = options.filter((o) => o.totalNpr != null && (o.status === "open" || o.status === "accepted"));
  const cheapest = priced.length > 1 ? priced.reduce((a, b) => (b.totalNpr! < a.totalNpr! ? b : a)) : null;
  const wa = contact.whatsapp ? `https://wa.me/${contact.whatsapp}` : contact.whatsappLink || "";

  return (
    <div className="qv">
      <header className="qv-head">
        <span className="eyebrow">Kansas Study Consulting · Cost estimate</span>
        <h1>{firstName ? `Hi ${firstName}, here is your estimate` : "Your cost estimate"}</h1>
        <p className="qv-by">
          Prepared {counsellor ? `by ${counsellor}, ` : ""}Kansas Study Consulting
          {quote.sentAt && ` · ${longDay(quote.sentAt.slice(0, 10))}`}
        </p>
        {options.length > 1 && <p className="qv-compare">You have {options.length} options. Compare them side by side below.</p>}
        <button type="button" className="qv-print" onClick={() => window.print()}>
          <Icon name="download" size={16} /> Print or save as PDF
        </button>
      </header>

      <div className={`qv-options${options.length > 1 ? " qv-multi" : ""}`}>
        {options.map((o) => (
          <OptionCard key={o.token || "draft"} q={o} cheapest={cheapest === o} onRespond={page.preview ? undefined : onRespond} wa={wa} />
        ))}
      </div>

      <footer className="qv-foot">
        <p>Questions? Talk to us before you decide. There is no obligation.</p>
        <div className="qv-contact">
          {wa && (
            <a className="btn btn-primary" href={wa} target="_blank" rel="noopener noreferrer">
              <Icon name="whatsapp" size={18} /> WhatsApp us
            </a>
          )}
          {contact.phone && (
            <a className="btn qv-call" href={`tel:${contact.phone.replace(/[^\d+]/g, "")}`}>
              Call {contact.phone}
            </a>
          )}
        </div>
      </footer>
    </div>
  );
}

function OptionCard({ q, cheapest, onRespond, wa }: { q: PublicQuote; cheapest: boolean; onRespond?: Respond; wa: string }) {
  const closed = q.status === "expired" || q.status === "withdrawn";
  const kansas = q.items.filter((i) => i.kind === "kansas" && !i.optional);
  const others = q.items.filter((i) => i.kind === "third_party" && !i.optional);
  const discounts = q.items.filter((i) => i.kind === "discount");
  const extras = q.items.filter((i) => i.optional);
  const sub = (list: typeof q.items) => list.reduce((s, i) => s + i.npr, 0);

  return (
    <article className={`qv-card${cheapest ? " qv-cheapest" : ""}${q.status === "accepted" ? " qv-chosen" : ""}`} aria-label={q.title}>
      {cheapest && <span className="qv-flag">Lowest total</span>}
      <h2>{q.title}</h2>
      {(q.university || q.intake) && (
        <p className="qv-sub">{[q.university, q.intake && `${longMonth(q.intake)} intake`].filter(Boolean).join(" · ")}</p>
      )}

      {closed ? (
        <div className="qv-closed">
          <p>
            <strong>{q.status === "expired" ? "This quote has expired." : "This quote has been withdrawn."}</strong> Fees and exchange rates
            change, so please contact us for an up-to-date estimate.
          </p>
          {wa && (
            <a className="btn btn-primary btn-sm" href={wa} target="_blank" rel="noopener noreferrer">
              <Icon name="whatsapp" size={16} /> Ask for a new quote
            </a>
          )}
        </div>
      ) : (
        <>
          {q.status === "accepted" && <p className="qv-state qv-state-ok">You chose this option. We&apos;ll be in touch to start.</p>}
          {q.status === "declined" && <p className="qv-state">You told us this option isn&apos;t for you.</p>}
          {q.intro && <p className="qv-intro">{q.intro}</p>}

          {kansas.length > 0 && (
            <Section title="Kansas fees" note="Paid to Kansas Study Consulting" total={sub(kansas)}>
              {kansas.map((i, n) => (
                <Line key={n} label={i.label} note={i.note} value={amount(i.currency, i.amount)} npr={i.currency !== "NPR" ? i.npr : null} />
              ))}
            </Section>
          )}
          {others.length > 0 && (
            <Section title="Paid to others (estimates)" note="Not paid to Kansas. Set by universities and governments" total={sub(others)}>
              {others.map((i, n) => (
                <Line
                  key={n}
                  label={i.label}
                  note={[i.paidTo && `Paid to: ${i.paidTo}`, i.note].filter(Boolean).join(" · ")}
                  value={amount(i.currency, i.amount)}
                  npr={i.currency !== "NPR" ? i.npr : null}
                />
              ))}
            </Section>
          )}
          {discounts.length > 0 && (
            <Section title="Discount">
              {discounts.map((i, n) => (
                <Line key={n} label={i.label} note={i.note} value={`− ${amount(i.currency, i.amount)}`} npr={null} />
              ))}
            </Section>
          )}

          <div className="qv-total">
            <span>Estimated total</span>
            <strong>{q.totalNpr != null ? npr(q.totalNpr) : "—"}</strong>
          </div>

          {extras.length > 0 && (
            <Section title="Optional extras" note="Not included in the total" total={q.optionalNpr ?? undefined}>
              {extras.map((i, n) => (
                <Line
                  key={n}
                  label={i.label}
                  note={[i.paidTo && `Paid to: ${i.paidTo}`, i.note].filter(Boolean).join(" · ")}
                  value={amount(i.currency, i.amount)}
                  npr={i.currency !== "NPR" ? i.npr : null}
                />
              ))}
            </Section>
          )}

          <p className="qv-small">
            {q.validUntil && (
              <>
                Valid until <strong>{longDay(q.validUntil)}</strong>.{" "}
              </>
            )}
            {q.rates && Object.keys(q.rates).length > 0 && (
              <>
                Exchange rates as of {longDay(q.ratesOn)}:{" "}
                {Object.entries(q.rates)
                  .map(([c, r]) => `1 ${c} = NPR ${r.toLocaleString("en-US", { maximumFractionDigits: 4 })}`)
                  .join(", ")}
                .{" "}
              </>
            )}
            Fees set by universities and governments can change.
          </p>
          {q.terms && <p className="qv-terms">{q.terms}</p>}

          {onRespond && <Reply q={q} onRespond={onRespond} />}
        </>
      )}
    </article>
  );
}

function Section({ title, note, total, children }: { title: string; note?: string; total?: number; children: React.ReactNode }) {
  return (
    <section className="qv-sec">
      <h3>
        {title}
        {note && <small>{note}</small>}
      </h3>
      <ul>{children}</ul>
      {total != null && total > 0 && (
        <p className="qv-subtotal">
          <span>Subtotal</span>
          <span>{nprShort(total)}</span>
        </p>
      )}
    </section>
  );
}

function Line({ label, note, value, npr: inNpr }: { label: string; note: string; value: string; npr: number | null }) {
  return (
    <li className="qv-line">
      <div>
        <span>{label}</span>
        {note && <small>{note}</small>}
      </div>
      <div className="qv-amt">
        <span>{value}</span>
        {inNpr != null && <small>≈ {nprShort(inNpr)}</small>}
      </div>
    </li>
  );
}

function Reply({ q, onRespond }: { q: PublicQuote; onRespond: Respond }) {
  const [asking, setAsking] = useState(false);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState("");
  const [error, setError] = useState("");

  async function send(response: "accepted" | "declined" | "question") {
    setBusy(true);
    setError("");
    try {
      await onRespond(q.token, response, response === "question" ? note : "");
      setDone(
        response === "accepted"
          ? "Thank you! Your counsellor will contact you soon to get started."
          : response === "question"
            ? "Thanks, we've got your question. Your counsellor will reply soon."
            : "Thanks for letting us know.",
      );
      setAsking(false);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't send. Please try again.");
    } finally {
      setBusy(false);
    }
  }

  if (done)
    return (
      <p className="qv-state qv-state-ok" role="status">
        <Icon name="check" size={16} /> {done}
      </p>
    );
  return (
    <div className="qv-reply">
      {asking ? (
        <div className="qv-ask">
          <label htmlFor={`ask-${q.token}`}>Your question</label>
          <textarea id={`ask-${q.token}`} rows={3} maxLength={1000} value={note} onChange={(e) => setNote(e.target.value)} />
          <div className="qv-reply-row">
            <button type="button" className="btn btn-primary btn-sm" disabled={busy || !note.trim()} onClick={() => send("question")}>
              Send question
            </button>
            <button type="button" className="link-btn" onClick={() => setAsking(false)}>
              Cancel
            </button>
          </div>
        </div>
      ) : (
        <div className="qv-reply-row">
          {q.status !== "accepted" && (
            <button type="button" className="btn btn-primary" disabled={busy} onClick={() => send("accepted")}>
              I&apos;d like to go with this option
            </button>
          )}
          <button type="button" className="btn btn-outline" disabled={busy} onClick={() => setAsking(true)}>
            I have a question
          </button>
          {q.status === "open" && (
            <button type="button" className="link-btn" disabled={busy} onClick={() => send("declined")}>
              Not for me
            </button>
          )}
        </div>
      )}
      {error && (
        <p className="qv-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}
