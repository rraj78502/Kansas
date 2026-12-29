"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import AutomationEditor, { newStep, saveErrors, type AutomationDraft } from "@/components/admin/AutomationEditor";
import { adminApi, type Automation, type AutomationOptions } from "@/lib/admin";

const noConditions = { sources: [], formId: 0, countries: [], stages: [] };

/** Examples to start from; staff and templates are left for the Manager to choose. */
function examples(o: AutomationOptions): { key: string; title: string; text: string; draft: AutomationDraft }[] {
  const sms = o.templates.find((t) => t.note === "sms")?.id ?? 0;
  const email = o.templates.find((t) => t.note === "email")?.id ?? 0;
  return [
    {
      key: "share",
      title: "Share new enquiries between counsellors",
      text: "Each new enquiry goes to the next counsellor in turn, with a call task for the same day.",
      draft: {
        name: "Share new enquiries",
        trigger: "new_enquiry",
        conditions: noConditions,
        steps: [newStep("assign"), { ...newStep("task"), title: "Call {{first_name}} about their enquiry", kind: "call", priority: "high", dueDays: 0 }],
      },
    },
    {
      key: "welcome",
      title: "Welcome every new enquiry",
      text: "Send a template straight away so the student knows we have their enquiry.",
      draft: { name: "Welcome message", trigger: "new_enquiry", conditions: noConditions, steps: [{ type: "message", templateId: sms || email }] },
    },
    {
      key: "visa",
      title: "When a visa is granted",
      text: "Congratulate the student and add a pre-departure briefing task.",
      draft: {
        name: "Visa granted: next steps",
        trigger: "stage",
        conditions: { ...noConditions, stages: ["visa_granted"] },
        steps: [
          { type: "message", templateId: email || sms },
          { ...newStep("task"), title: "Book a pre-departure briefing with {{first_name}}", kind: "meeting", dueDays: 2 },
        ],
      },
    },
    {
      key: "blank",
      title: "Start from nothing",
      text: "Choose the trigger and the steps yourself.",
      draft: { name: "", trigger: "new_enquiry", conditions: noConditions, steps: [] },
    },
  ];
}

export default function NewAutomationPage() {
  const router = useRouter();
  const [o, setO] = useState<AutomationOptions | null>(null);
  const [error, setError] = useState("");
  const [draft, setDraft] = useState<AutomationDraft | null>(null);
  useEffect(() => {
    adminApi<AutomationOptions>("/automations")
      .then(setO)
      .catch((e) => setError(e.message));
  }, []);

  async function save(d: AutomationDraft) {
    try {
      const a = await adminApi<Automation>("/automations", { method: "POST", body: d });
      router.replace(`/admin/automations/${a.id}?created=1`);
      return null;
    } catch (e) {
      return saveErrors(e);
    }
  }

  return (
    <>
      <Link href="/admin/automations" className="back-link">
        ← Automations
      </Link>
      <div className="admin-head">
        <div>
          <h1>New automation</h1>
          <p>It stays off until you switch it on, so you can save it and come back.</p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {!o ? (
        !error && <p className="muted">Loading…</p>
      ) : !draft ? (
        <section className="panel">
          <h2>Start from</h2>
          <div className="au-examples">
            {examples(o).map((x) => (
              <button key={x.key} type="button" className="au-example" onClick={() => setDraft(x.draft)}>
                <strong>{x.title}</strong>
                <span>{x.text}</span>
              </button>
            ))}
          </div>
        </section>
      ) : (
        <AutomationEditor initial={draft} options={o} onSave={save} fresh />
      )}
    </>
  );
}
