// Lead forms built in the admin panel (see backend internal/api/forms.go).

export type FieldType = "text" | "textarea" | "email" | "phone" | "number" | "date" | "select" | "radio" | "checkboxes" | "consent";

export type FormField = {
  key: string;
  type: FieldType;
  label: string;
  required: boolean;
  options?: string[];
  placeholder?: string;
  help?: string;
  preset?: string;
};

/** What visitors get from GET /api/forms/{slug}. */
export type PublicForm = {
  slug: string;
  title: string;
  intro: string;
  fields: FormField[];
  submitLabel: string;
  successMessage: string;
};

export type LeadForm = PublicForm & {
  id: number;
  name: string;
  defaultSource: string;
  active: boolean;
  createdAt: string;
  updatedAt: string;
  leads: number;
  leads30: number;
  lastLeadAt: string | null;
};

export type FieldPreset = { key: string; type: FieldType; label: string; options?: string[] };

export const fieldTypes: { value: FieldType; label: string }[] = [
  { value: "text", label: "Short answer" },
  { value: "textarea", label: "Paragraph" },
  { value: "email", label: "Email" },
  { value: "phone", label: "Phone" },
  { value: "number", label: "Number" },
  { value: "date", label: "Date" },
  { value: "select", label: "Dropdown" },
  { value: "radio", label: "Multiple choice" },
  { value: "checkboxes", label: "Checkboxes" },
  { value: "consent", label: "Agreement tick box" },
];

export const choiceTypes: FieldType[] = ["select", "radio", "checkboxes"];

/** Questions whose answers fill the enquiry's own columns. name and phone are always on the form. */
export const columnKeys: Record<string, FieldType | ""> = { name: "text", email: "email", phone: "phone", message: "textarea", country: "", course: "" };

/** The form's public address, with an optional campaign tag and channel. */
export function formUrl(origin: string, slug: string, src = "", channel = ""): string {
  const qs = new URLSearchParams();
  if (src) qs.set("src", src);
  if (channel) qs.set("ch", channel);
  return `${origin}/f/${slug}${qs.size ? `?${qs}` : ""}`;
}

/** Lower-case tag for ?src=, as the server stores it. */
export const cleanTag = (s: string) =>
  s
    .toLowerCase()
    .trim()
    .replace(/\s+/g, "-")
    .replace(/[^a-z0-9._-]+/g, "")
    .replace(/^[-.]+|[-.]+$/g, "")
    .slice(0, 80);

/** A question key from its label: "IELTS score" → "ielts_score". */
export function keyFromLabel(label: string, taken: string[]): string {
  let base = label
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .replace(/^(\d)/, "q_$1")
    .slice(0, 34);
  if (!base) base = "question";
  let key = base;
  for (let n = 2; taken.includes(key); n++) key = `${base}_${n}`;
  return key;
}

export const slugFromName = (name: string) =>
  name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60) || "form";

/** Server side: an active form by its link name, or null. Always fresh, so edits and switching a form off show at once. */
export async function fetchPublicForm(slug: string): Promise<PublicForm | null> {
  if (!/^[a-z0-9][a-z0-9-]{1,60}$/.test(slug)) return null;
  const backend = process.env.BACKEND_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${backend}/api/forms/${slug}`, { cache: "no-store", signal: AbortSignal.timeout(5000) });
    if (!res.ok) return null;
    return (await res.json()) as PublicForm;
  } catch {
    return null;
  }
}
