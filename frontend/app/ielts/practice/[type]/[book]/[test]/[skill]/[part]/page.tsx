import type { Metadata } from "next";
import { notFound } from "next/navigation";
import Player from "@/components/ielts/Player";
import { bookKind, partCount, sectionName, type Skill, skills } from "@/lib/ielts";

type Params = { type: string; book: string; test: string; skill: string; part: string };

function parse(p: Params) {
  const kind = bookKind(p.type);
  const book = Number(p.book);
  const test = Number(p.test);
  const part = Number(p.part);
  const skill = p.skill as Skill;
  if (!kind || !skills.includes(skill) || !Number.isInteger(book) || book < 1 || book > 99 || !Number.isInteger(test) || test < 1 || test > 9) return null;
  if (!Number.isInteger(part) || part < 1 || part > partCount[skill]) return null;
  return { kind, book, test, skill, part };
}

export async function generateMetadata({ params }: { params: Promise<Params> }): Promise<Metadata> {
  const p = parse(await params);
  return { title: p ? sectionName(p.kind, p.book, p.test, p.skill, p.part) : "IELTS practice", robots: { index: false } };
}

export default async function Page({ params }: { params: Promise<Params> }) {
  const p = parse(await params);
  if (!p) notFound();
  return <Player {...p} />;
}
