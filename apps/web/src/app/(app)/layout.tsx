import Link from "next/link";
import { auth, signOut } from "@/auth";
import { LogoMark } from "@/components/Logo";
import { SideNav } from "@/components/SideNav";

export default async function AppLayout({ children }: LayoutProps<"/">) {
  const session = await auth();
  return (
    <div style={{ minHeight: "100vh", display: "flex", flexWrap: "wrap", background: "var(--color-paper)" }}>
      <aside style={{ flex: "1 1 240px", maxWidth: "100%", background: "var(--color-deep)", borderRight: "1px solid var(--color-rule)", padding: "16px 12px", display: "flex", flexDirection: "column" }}>
        <Link href="/dashboard" style={{ display: "flex", alignItems: "center", gap: 8, fontSize: 17, fontWeight: 600, padding: "4px 12px 24px" }}>
          <LogoMark />
          HireReady
        </Link>
        <SideNav />
        <div style={{ marginTop: "auto", padding: "24px 12px 0", fontSize: 14 }}>
          <div className="ink2" style={{ overflowWrap: "anywhere" }}>{session?.user?.name || session?.user?.email}</div>
          <form
            action={async () => {
              "use server";
              await signOut({ redirectTo: "/" });
            }}
          >
            <button type="submit" className="tlink" style={{ background: "none", border: 0, padding: "4px 0", font: "inherit", cursor: "pointer" }}>
              Sign out
            </button>
          </form>
        </div>
      </aside>
      <main style={{ flex: "999 1 560px", minWidth: 0, padding: 32 }}>{children}</main>
    </div>
  );
}
