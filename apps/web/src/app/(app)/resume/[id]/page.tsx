import type { Metadata } from "next";
import { Report } from "@/components/resume/Report";

export const metadata: Metadata = { title: "Resume score" };

export default async function ResumeReportPage({ params }: PageProps<"/resume/[id]">) {
  const { id } = await params;
  return <Report id={id} />;
}
