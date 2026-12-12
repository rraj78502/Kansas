import type { Plan, Process } from "@/lib/ielts";

const U = 40; // pixels per plan grid unit

/** A simple map or floor plan for labelling questions. Lettered places are the answers. */
export function PlanView({ plan, title }: { plan: Plan; title?: string }) {
  const W = plan.width * U;
  const H = plan.height * U;
  const lettered = plan.places.filter((p) => p.letter);
  const landmarks = plan.places.filter((p) => p.label);
  return (
    <figure className="ic-figure id-plan">
      {title && <figcaption>{title}</figcaption>}
      <svg viewBox={`-8 -8 ${W + 16} ${H + 16}`} role="img" aria-label={title || "Map"}>
        <rect x={0} y={0} width={W} height={H} className="id-ground" rx={8} />
        {(plan.paths ?? []).map((p, i) => {
          const pts = p.points.map(([x, y]) => `${x * U},${y * U}`).join(" ");
          const [a, b] = [p.points[0], p.points[p.points.length - 1]];
          const vertical = Math.abs(b[0] - a[0]) < Math.abs(b[1] - a[1]);
          const mid = p.points[Math.floor((p.points.length - 1) / 2)];
          const next = p.points[Math.floor((p.points.length - 1) / 2) + 1] ?? mid;
          const lx = ((mid[0] + next[0]) / 2) * U;
          const ly = ((mid[1] + next[1]) / 2) * U;
          return (
            <g key={i} className={`id-path ${p.kind === "footpath" ? "is-foot" : "is-road"}`}>
              <polyline points={pts} />
              {p.label && (
                <text x={lx} y={ly} dy={4} textAnchor="middle" transform={vertical ? `rotate(-90 ${lx} ${ly})` : undefined}>
                  {p.label}
                </text>
              )}
            </g>
          );
        })}
        {plan.places.map((p, i) => {
          const x = p.x * U, y = p.y * U, w = p.w * U, h = p.h * U;
          return (
            <g key={i} className={`id-place is-${p.kind || "building"}${p.letter ? " is-lettered" : ""}`}>
              <rect x={x + 2} y={y + 2} width={w - 4} height={h - 4} rx={p.kind === "water" ? Math.min(w, h) / 2 : 6} />
              {p.letter ? (
                <>
                  <circle cx={x + w / 2} cy={y + h / 2} r={14} className="id-letter-bg" />
                  <text x={x + w / 2} y={y + h / 2} dy={5} textAnchor="middle" className="id-letter">
                    {p.letter}
                  </text>
                </>
              ) : (
                <foreignObject x={x + 4} y={y + 4} width={w - 8} height={h - 8}>
                  <div className="id-label">{p.label}</div>
                </foreignObject>
              )}
            </g>
          );
        })}
        {plan.north && (
          <g className="id-north" transform={`translate(${W - 26} 30)`}>
            <path d="M0 -18 L8 6 L0 1 L-8 6 Z" />
            <text y={22} textAnchor="middle">N</text>
          </g>
        )}
      </svg>
      <p className="sr-only">
        Map with places {lettered.map((p) => p.letter).join(", ")}. Labelled places: {landmarks.map((p) => p.label).join("; ")}.
      </p>
    </figure>
  );
}

/** A process or life-cycle diagram: stages joined by arrows. */
export function ProcessView({ process }: { process: Process }) {
  return (
    <figure className="ic-figure id-process">
      <figcaption>{process.title}</figcaption>
      <ol className={process.cycle ? "is-cycle" : ""}>
        {process.stages.map((s, i) => (
          <li key={i}>
            <span className="id-step">{i + 1}</span>
            <strong>{s.label}</strong>
            {s.note && <small>{s.note}</small>}
          </li>
        ))}
      </ol>
      {process.cycle && <p className="id-cycle-note">↻ The cycle then begins again at stage 1.</p>}
    </figure>
  );
}
