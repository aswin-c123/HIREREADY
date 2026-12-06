import type { Metadata } from "next";
import { Practice } from "@/components/practice/Practice";

export const metadata: Metadata = { title: "Aptitude practice" };

export default async function PracticePage({ params }: PageProps<"/aptitude/practice/[topic]">) {
  const { topic } = await params;
  return <Practice mod="aptitude" topic={topic} />;
}
