import type { Metadata } from "next";
import { Download } from "@/components/resume/Download";

export const metadata: Metadata = { title: "Your new resume" };

export default async function ResumeDownloadPage({ params }: PageProps<"/resume/[id]/download">) {
  const { id } = await params;
  return <Download id={id} />;
}
