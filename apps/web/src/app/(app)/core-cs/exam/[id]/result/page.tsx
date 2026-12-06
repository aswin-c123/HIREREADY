import type { Metadata } from "next";
import { Result } from "@/components/practice/Result";

export const metadata: Metadata = { title: "Exam result" };

export default async function ResultPage({ params }: PageProps<"/core-cs/exam/[id]/result">) {
  const { id } = await params;
  return <Result mod="core-cs" id={id} />;
}
