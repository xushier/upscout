import type { ReactNode } from "react";
import { Navigate, Outlet, Route, Routes, useLocation } from "react-router-dom";
import { Loader2 } from "lucide-react";
import { Toaster } from "sonner";
import { AuthProvider, useAuth } from "@/lib/auth";
import { useTheme } from "@/lib/theme";
import { Layout } from "@/components/layout";
import LoginPage from "@/pages/login";
import OverviewPage from "@/pages/overview";
import UpsDetailPage from "@/pages/ups-detail";
import EventsPage from "@/pages/events";
import ChannelsPage from "@/pages/channels";
import SettingsPage from "@/pages/settings";
import AboutPage from "@/pages/about";

function Splash() {
  return (
    <div className="flex min-h-dvh items-center justify-center">
      <Loader2 className="size-6 animate-spin text-muted-foreground" />
    </div>
  );
}

function RequireAuth() {
  const { user, loading } = useAuth();
  const location = useLocation();
  if (loading) return <Splash />;
  if (!user) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
  }
  return <Outlet />;
}

function GuestOnly({ children }: { children: ReactNode }) {
  const { user, loading } = useAuth();
  if (loading) return <Splash />;
  if (user) return <Navigate to="/" replace />;
  return <>{children}</>;
}

export default function App() {
  const { dark } = useTheme();
  return (
    <AuthProvider>
      <Routes>
        <Route
          path="/login"
          element={
            <GuestOnly>
              <LoginPage />
            </GuestOnly>
          }
        />
        <Route element={<RequireAuth />}>
          <Route element={<Layout />}>
            <Route index element={<OverviewPage />} />
            <Route path="ups/:id" element={<UpsDetailPage />} />
            <Route path="events" element={<EventsPage />} />
            <Route path="channels" element={<ChannelsPage />} />
            <Route path="settings" element={<SettingsPage />} />
            <Route path="about" element={<AboutPage />} />
          </Route>
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
      <Toaster
        theme={dark ? "dark" : "light"}
        position="top-center"
        richColors
        closeButton
        toastOptions={{ classNames: { toast: "rounded-xl border shadow-lg" } }}
      />
    </AuthProvider>
  );
}
