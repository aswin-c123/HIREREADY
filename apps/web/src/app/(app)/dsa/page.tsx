import type { Metadata } from "next";
import { Roadmap } from "./Roadmap";

export const metadata: Metadata = { title: "DSA roadmap" };

export default async function DsaPage({ searchParams }: PageProps<"/dsa">) {
  const { topic } = await searchParams;
  return <Roadmap initialTopic={typeof topic === "string" ? topic : undefined} />;
}
