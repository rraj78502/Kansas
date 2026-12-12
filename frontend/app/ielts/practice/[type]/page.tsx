import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";
import Library from "@/components/ielts/Library";
import { bookKind } from "@/lib/ielts";
import { getLibrary } from "@/lib/ielts-server";

export async function generateMetadata({ params }: { params: Promise<{ type: string }> }): Promise<Metadata> {
  const { type } = await params;
  if (type !== "general-training") return {};
  return {
    title: "IELTS General Training Practice Tests",
    description: "Free full IELTS General Training practice tests: listening, reading, writing and speaking, with instant marking and band scores.",
    alternates: { canonical: "/ielts/practice/general-training" },
  };
}

export default async function Page({ params }: { params: Promise<{ type: string }> }) {
  const { type } = await params;
  const kind = bookKind(type);
  if (!kind) notFound();
  if (kind === "academic") redirect("/ielts/practice");
  return <Library kind={kind} books={await getLibrary()} />;
}
