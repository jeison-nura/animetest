import { SessionButton } from "@features/auth";
import { MyListProvider } from "@features/my-list";
import { SideNav } from "@features/navigation";

export default function MainLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <div className="flex min-h-screen bg-night">
      <SideNav footer={<SessionButton />} />
      <main className="min-w-0 flex-1 overflow-x-hidden overflow-y-auto">
        <MyListProvider>{children}</MyListProvider>
      </main>
    </div>
  );
}
