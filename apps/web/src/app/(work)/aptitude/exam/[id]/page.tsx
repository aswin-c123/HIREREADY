import type { Metadata } from "next";
import { Runner } from "@/components/practice/Runner";

export const metadata: Metadata = { title: "Exam in progress" };

export default async function ExamPage({ params }: PageProps<"/aptitude/exam/[id]">) {
  const { id } = await params;
  return <Runner mod="aptitude" id={id} />;
}
