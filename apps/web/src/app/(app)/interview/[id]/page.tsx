import type { Metadata } from "next";
import { Detail } from "@/components/interview/Detail";

export const metadata: Metadata = { title: "Mock interview" };

export default async function InterviewDetailPage({ params }: PageProps<"/interview/[id]">) {
  const { id } = await params;
  return <Detail id={id} />;
}
