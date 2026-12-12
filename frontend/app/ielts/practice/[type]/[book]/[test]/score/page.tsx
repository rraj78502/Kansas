import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import ScoreView from "@/components/ielts/ScoreView";
import { bookKind } from "@/lib/ielts";

type Params = { type: string; book: string; test: string };

export const metadata: Metadata = { title: "Your results", robots: { index: false } };

export default async function Page({ params }: { params: Promise<Params> }) {
  const p = await params;
  const kind = bookKind(p.type);
  const book = Number(p.book);
  const test = Number(p.test);
  if (!kind || !Number.isInteger(book) || book < 1 || book > 99 || !Number.isInteger(test) || test < 1 || test > 9) notFound();
  return (
    <Suspense>
      <ScoreView kind={kind} book={book} test={test} />
    </Suspense>
  );
}
