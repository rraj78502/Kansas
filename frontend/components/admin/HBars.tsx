import { formatNumber, type LabelCount } from "@/lib/admin";

/** Horizontal bars for a ranked breakdown: one hue, label and value as text. */
export default function HBars({ data, label }: { data: LabelCount[]; label: (s: string) => string }) {
  if (!data.length) return <p className="muted">No enquiries yet.</p>;
  const max = Math.max(...data.map((d) => d.count));
  return (
    <ul className="hbars">
      {data.map((d) => (
        <li key={d.label} className="hbar-row">
          <div className="hbar-top">
            <span>{label(d.label)}</span>
            <span>{formatNumber(d.count)}</span>
          </div>
          <div className="hbar-track" aria-hidden="true">
            <div className="hbar-fill" style={{ width: `${(d.count / max) * 100}%` }} />
          </div>
        </li>
      ))}
    </ul>
  );
}
