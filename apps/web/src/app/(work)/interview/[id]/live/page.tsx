import type { Metadata } from "next";
import { Room } from "@/components/interview/Room";

export const metadata: Metadata = { title: "Interview in progress" };

export default async function LivePage({ params }: PageProps<"/interview/[id]/live">) {
  const { id } = await params;
  return <Room id={id} />;
}
