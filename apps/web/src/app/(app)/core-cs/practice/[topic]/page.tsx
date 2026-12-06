import type { Metadata } from "next";
import { Practice } from "@/components/practice/Practice";

export const metadata: Metadata = { title: "Core CS practice" };

export default async function PracticePage({ params }: PageProps<"/core-cs/practice/[topic]">) {
  const { topic } = await params;
  return <Practice mod="core-cs" topic={topic} />;
}
