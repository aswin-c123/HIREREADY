import type { Metadata } from "next";
import { Improve } from "@/components/resume/Improve";

export const metadata: Metadata = { title: "Improve your resume" };

export default async function ResumeImprovePage({ params }: PageProps<"/resume/[id]/improve">) {
  const { id } = await params;
  return <Improve id={id} />;
}
