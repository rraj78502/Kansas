"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import { ieltsApi, type MeData } from "@/lib/ielts";
import { useShell } from "./IeltsShell";

/** "Continue where you left off", for signed-in students. */
export default function LastPractice() {
  const { student } = useShell();
  const [me, setMe] = useState<MeData | null>(null);
  useEffect(() => {
    if (!student) return;
    ieltsApi<MeData>("/me", { quiet: true })
      .then(setMe)
      .catch(() => {});
  }, [student]);
  if (!me?.last) return null;
  return (
    <Link href={me.last.path} className="il-last">
      <Icon name="refresh" size={18} />
      <span>
        <small>Continue where you left off</small>
        <strong>{me.last.label}</strong>
      </span>
      <Icon name="arrow" size={16} />
    </Link>
  );
}
