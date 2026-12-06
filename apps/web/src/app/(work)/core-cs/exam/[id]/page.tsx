import type { Metadata } from "next";
import { Runner } from "@/components/practice/Runner";

export const metadata: Metadata = { title: "Exam in progress" };

export default async function ExamPage({ params }: PageProps<"/core-cs/exam/[id]">) {
  const { id } = await params;
  return <Runner mod="core-cs" id={id} />;
}
