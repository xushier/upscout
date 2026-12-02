import { useEffect, useRef, useState } from "react";
import { NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Bell,
  Info,
  LayoutDashboard,
  LogOut,
  Megaphone,
  Menu,
  Monitor,
  Moon,
  Settings as SettingsIcon,
  Sun,
  type LucideIcon,
} from "lucide-react";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useTheme, type ThemeMode } from "@/lib/theme";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { Logo } from "@/components/logo";

interface NavItem {
  to: string;
  label: string;
  icon: LucideIcon;
  end?: boolean;
}

const NAV: NavItem[] = [
  { to: "/", label: "总览", icon: LayoutDashboard, end: true },
  { to: "/events", label: "事件中心", icon: Bell },
  { to: "/channels", label: "通知渠道", icon: Megaphone },
  { to: "/settings", label: "设置", icon: SettingsIcon },
  { to: "/about", label: "关于", icon: Info },
];

const TABS: NavItem[] = [
  { to: "/", label: "总览", icon: LayoutDashboard, end: true },
  { to: "/events", label: "事件", icon: Bell },
  { to: "/channels", label: "通知", icon: Megaphone },
  { to: "/settings", label: "设置", icon: SettingsIcon },
];

const PAGE_TITLES: Record<string, string> = {
  "/": "总览",
  "/events": "事件中心",
  "/channels": "通知渠道",
  "/settings": "设置",
  "/about": "关于",
};

function NavItems({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav className="flex flex-col gap-1">
      {NAV.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.end}
          onClick={onNavigate}
          className={({ isActive }) =>
            cn(
              "flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
              isActive
                ? "bg-primary/10 text-primary"
                : "text-muted-foreground hover:bg-accent hover:text-foreground",
            )
          }
        >
          <item.icon className="size-4" />
          {item.label}
        </NavLink>
      ))}
    </nav>
  );
}

const MODES: { value: ThemeMode; label: string; icon: LucideIcon }[] = [
  { value: "light", label: "浅色", icon: Sun },
  { value: "dark", label: "深色", icon: Moon },
  { value: "system", label: "跟随", icon: Monitor },
];

function ModeSegmented() {
  const { mode, setMode } = useTheme();
  const qc = useQueryClient();
  const mutation = useMutation({
    mutationFn: (next: ThemeMode) => api.updateSettings({ "appearance.mode": next }),
    onSuccess: (data) => qc.setQueryData(["settings"], data),
  });

  return (
    <div className="grid grid-cols-3 gap-1 rounded-lg bg-muted p-1">
      {MODES.map((m) => (
        <button
          key={m.value}
          type="button"
          onClick={() => {
            setMode(m.value);
            mutation.mutate(m.value);
          }}
          className={cn(
            "flex items-center justify-center gap-1 rounded-md py-1.5 text-[11px] transition-colors",
            mode === m.value
              ? "bg-card font-medium text-foreground shadow-sm"
              : "text-muted-foreground hover:text-foreground",
          )}
        >
          <m.icon className="size-3.5" />
          {m.label}
        </button>
      ))}
    </div>
  );
}

function UserBlock({ onLoggedOut }: { onLoggedOut?: () => void }) {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);

  async function handleLogout() {
    if (busy) return;
    setBusy(true);
    try {
      await logout();
      onLoggedOut?.();
      navigate("/login", { replace: true });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex items-center gap-2 rounded-lg border bg-card px-2.5 py-2">
      <div className="flex size-7 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-bold text-primary">
        {(user?.username ?? "A").slice(0, 1).toUpperCase()}
      </div>
      <div className="min-w-0 flex-1 truncate text-xs font-medium">{user?.username ?? "管理员"}</div>
      <Button
        variant="ghost"
        size="icon-sm"
        onClick={handleLogout}
        disabled={busy}
        title="退出登录"
        aria-label="退出登录"
      >
        <LogOut />
      </Button>
    </div>
  );
}

function useServerAppearance() {
  const { applyServer } = useTheme();
  const applied = useRef(false);
  const query = useQuery({ queryKey: ["settings"], queryFn: api.settings, staleTime: 5 * 60_000 });
  useEffect(() => {
    if (query.data && !applied.current) {
      applied.current = true;
      applyServer(query.data["appearance.mode"], query.data["appearance.theme"]);
    }
  }, [query.data, applyServer]);
}

export function Layout() {
  const [sheetOpen, setSheetOpen] = useState(false);
  const location = useLocation();
  useServerAppearance();

  useEffect(() => {
    const title = location.pathname.startsWith("/ups/")
      ? "UPS 详情"
      : PAGE_TITLES[location.pathname];
    document.title = title ? `${title} · UPScout` : "UPScout";
  }, [location.pathname]);

  return (
    <div className="min-h-dvh">
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-[220px] flex-col border-r bg-card/40 md:flex">
        <div className="p-5">
          <Logo />
        </div>
        <div className="flex-1 overflow-y-auto px-3">
          <NavItems />
        </div>
        <div className="space-y-3 p-3">
          <ModeSegmented />
          <UserBlock />
        </div>
      </aside>

      <div className="md:pl-[220px]">
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b bg-background/85 px-4 backdrop-blur md:hidden">
          <Logo />
          <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
            <SheetTrigger asChild>
              <Button variant="ghost" size="icon" aria-label="打开导航菜单">
                <Menu />
              </Button>
            </SheetTrigger>
            <SheetContent side="left" className="p-0">
              <SheetTitle className="sr-only">导航菜单</SheetTitle>
              <div className="flex h-full flex-col gap-6 p-4">
                <Logo />
                <NavItems onNavigate={() => setSheetOpen(false)} />
                <div className="mt-auto space-y-3">
                  <ModeSegmented />
                  <UserBlock onLoggedOut={() => setSheetOpen(false)} />
                </div>
              </div>
            </SheetContent>
          </Sheet>
        </header>

        <main className="mx-auto w-full max-w-6xl px-4 pb-24 pt-4 md:px-8 md:pb-10 md:pt-8">
          <Outlet />
        </main>
      </div>

      <nav className="fixed inset-x-0 bottom-0 z-30 border-t bg-card/95 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden">
        <div className="grid grid-cols-4">
          {TABS.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) =>
                cn(
                  "flex flex-col items-center gap-1 py-2 text-[11px] transition-colors",
                  isActive ? "font-medium text-primary" : "text-muted-foreground",
                )
              }
            >
              <item.icon className="size-5" />
              {item.label}
            </NavLink>
          ))}
        </div>
      </nav>
    </div>
  );
}
