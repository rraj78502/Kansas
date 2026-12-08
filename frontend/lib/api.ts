export type FieldErrors = Partial<Record<string, string>>;

export class ApiError extends Error {
  constructor(message: string, public fields: FieldErrors = {}) {
    super(message);
  }
}

/** POST JSON to the Go API (proxied through Next.js at /api/*). */
export async function postJSON<T = unknown>(path: string, body: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
  } catch {
    throw new ApiError("We couldn't reach the server. Please check your connection and try again.");
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(data.error ?? "Something went wrong. Please try again.", data.fields ?? {});
  }
  return data as T;
}

export const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
export const phonePattern = /^\+?[0-9\s-]{7,16}$/;
