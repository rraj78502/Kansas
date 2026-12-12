import "server-only";
import type { HomeData, LibraryBook } from "./ielts";

const backend = process.env.BACKEND_URL ?? "http://localhost:8080";

async function get<T>(path: string, revalidate: number): Promise<T | null> {
  try {
    const res = await fetch(`${backend}${path}`, { next: { revalidate, tags: ["ielts"] } });
    if (!res.ok) return null;
    return (await res.json()) as T;
  } catch {
    return null;
  }
}

export async function getLibrary(): Promise<LibraryBook[] | null> {
  const d = await get<{ books: LibraryBook[] }>("/api/ielts/library", 60);
  return d ? d.books : null;
}

export async function getHome(): Promise<HomeData | null> {
  return get<HomeData>("/api/ielts/home", 0);
}
