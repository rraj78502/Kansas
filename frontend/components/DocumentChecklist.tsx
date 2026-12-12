"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { checklists } from "@/lib/checklists";
import { studentApi, StudentApiError } from "@/lib/student";
import { flagUrl } from "@/lib/site";

type Done = Record<string, string[]>;
const KEY = "kansas-checklist";

function readLocal(): Done {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? "{}") as Done;
  } catch {
    return {};
  }
}

export default function DocumentChecklist({ initial = "uk" }: { initial?: "uk" | "au" }) {
  const [active, setActive] = useState<"uk" | "au">(initial);
  const [done, setDone] = useState<Done>({});
  const [signedIn, setSignedIn] = useState<boolean | null>(null);
  const [needsPhone, setNeedsPhone] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    const local = readLocal();
    setDone(local);
    try {
      let server = (await studentApi<{ done: Done }>("/checklist", { quiet: true })).done;
      // Bring across anything ticked before signing in.
      for (const list of Object.keys(local)) {
        const missing = (local[list] ?? []).filter((i) => !(server[list] ?? []).includes(i));
        if (missing.length) server = (await studentApi<{ done: Done }>("/checklist", { method: "PUT", body: { list, items: missing, done: true }, quiet: true })).done;
      }
      setDone(server);
      localStorage.setItem(KEY, JSON.stringify(server));
      setSignedIn(true);
    } catch (err) {
      setNeedsPhone(err instanceof StudentApiError && err.data.needsPhone === true);
      setSignedIn(false);
    }
  }, []);
  useEffect(() => {
    load();
  }, [load]);

  async function toggle(list: string, item: string, on: boolean) {
    const next = { ...done, [list]: on ? [...(done[list] ?? []), item] : (done[list] ?? []).filter((i) => i !== item) };
    setDone(next);
    localStorage.setItem(KEY, JSON.stringify(next));
    if (signedIn) {
      try {
        await studentApi("/checklist", { method: "PUT", body: { list, item, done: on }, quiet: true });
        setError("");
      } catch {
        setError("Couldn't save to your account. Your ticks are kept on this device.");
      }
    }
  }

  const list = checklists.find((c) => c.key === active)!;
  const total = list.phases.reduce((n, p) => n + p.items.length, 0);
  const ticked = list.phases.reduce((n, p) => n + p.items.filter((i) => (done[active] ?? []).includes(i.id)).length, 0);

  return (
    <div className="checklist">
      <div className="calc-tabs" role="tablist" aria-label="Country">
        {checklists.map((c) => (
          <button key={c.key} role="tab" aria-selected={active === c.key} className={active === c.key ? "active" : ""} onClick={() => setActive(c.key)}>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={flagUrl(c.flag)} alt="" width={22} height={16} /> {c.name.split(":")[0]}
          </button>
        ))}
      </div>
      <div className="checklist-head">
        <div>
          <h2>{list.name}</h2>
          <p className="muted-text">
            {signedIn
              ? "Saved to your account."
              : signedIn === false &&
                (needsPhone ? (
                  <>
                    Saved on this device. <Link href="/account/complete?next=/tools/document-checklist">Add your mobile number</Link> to save it to your account.
                  </>
                ) : (
                  <>
                    Saved on this device. <Link href="/account/login?next=/tools/document-checklist">Sign in</Link> or{" "}
                    <Link href="/account/signup?next=/tools/document-checklist">create a free account</Link> to keep it with you.
                  </>
                ))}
          </p>
        </div>
        <div className="progress-ring" aria-label={`${ticked} of ${total} done`}>
          <strong>
            {ticked}/{total}
          </strong>
          <span>done</span>
        </div>
      </div>
      <div className="progress-bar" aria-hidden="true">
        <span style={{ width: `${(ticked / total) * 100}%` }} />
      </div>
      {error && <p className="form-error">{error}</p>}
      {list.phases.map((phase, pi) => (
        <section key={phase.title} className="checklist-phase">
          <h3>
            <span>{pi + 1}</span> {phase.title}
          </h3>
          <ul>
            {phase.items.map((item) => {
              const on = (done[active] ?? []).includes(item.id);
              return (
                <li key={item.id} className={on ? "done" : ""}>
                  <label>
                    <input type="checkbox" checked={on} onChange={(e) => toggle(active, item.id, e.target.checked)} />
                    <span>
                      {item.label}
                      {item.note && <small>{item.note}</small>}
                    </span>
                  </label>
                </li>
              );
            })}
          </ul>
        </section>
      ))}
      <p className="calc-sources">
        Based on{" "}
        <a href={list.source.url} target="_blank" rel="noopener noreferrer">
          {list.source.name}
        </a>
        . Requirements can change and some depend on your situation; a counsellor can check your documents with you.
      </p>
    </div>
  );
}
