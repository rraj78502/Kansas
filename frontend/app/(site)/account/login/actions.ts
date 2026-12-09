"use server";

import { signIn } from "@/auth";
import { safeNext } from "@/lib/google";

export async function studentSignIn(formData: FormData) {
  const next = safeNext(String(formData.get("next") ?? ""), "/account");
  await signIn("google", { redirectTo: `/account/google?next=${encodeURIComponent(next)}` });
}
