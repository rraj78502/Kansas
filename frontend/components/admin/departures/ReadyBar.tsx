import { readiness, type Departure } from "@/lib/admin";

export default function ReadyBar({ d }: { d: Departure }) {
  const pct = readiness(d);
  const tone = pct >= 90 ? "ok" : d.overdue > 0 ? "bad" : "mid";
  return (
    <div className="dp-ready" title={`${d.requiredDone} of ${d.requiredTotal} required tasks done`}>
      <div className={`dp-bar dp-${tone}`}>
        <span style={{ width: `${pct}%` }} />
      </div>
      <small>{pct}%</small>
    </div>
  );
}
