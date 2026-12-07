import type { Metadata } from "next";
import { Setup } from "@/components/interview/Setup";

export const metadata: Metadata = { title: "New mock interview" };

export default async function NewInterviewPage({ searchParams }: PageProps<"/interview/new">) {
  const { check } = await searchParams;
  return <Setup check={typeof check === "string" ? check : undefined} />;
}
