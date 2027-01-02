import {
  Route,
  Routes,
  useLocation,
  useNavigate,
  Navigate,
} from "react-router-dom";
import { lazy, Suspense, useEffect } from "react";

import IndexPage from "@/pages/index";
import AdminLayout from "@/layouts/admin";
import H5Layout from "@/layouts/h5";
import H5SimpleLayout from "@/layouts/h5-simple";
import { isAdmin, isLoggedIn } from "@/utils/auth";
import { siteConfig, updateSiteConfig } from "@/config/site";
import { useH5Mode } from "@/hooks/useH5Mode";
import { SESSION_UPDATED_EVENT } from "@/utils/session";
import { useThemeContext } from "@/themes/context";
import { PageLoadingState } from "@/components/page-state";
import { ErrorBoundary } from "@/components/error-boundary";

const ChangePasswordPage = lazy(() => import("@/pages/change-password"));
const loadDashboard = () => import("@/pages/dashboard");
const loadNodeHub = () => import("@/pages/node-hub");
const loadTunnel = () => import("@/pages/tunnel");
const loadForward = () => import("@/pages/forward");
const loadConfig = () => import("@/pages/config");

const DashboardPage = lazy(loadDashboard);
const NodePage = lazy(loadNodeHub);
const TunnelPage = lazy(loadTunnel);
const ForwardPage = lazy(loadForward);
const ConfigPage = lazy(loadConfig);
const MonitorPage = lazy(() => import("@/pages/monitor"));
const ProfilePage = lazy(() => import("@/pages/profile"));
const GithubCallbackPage = lazy(() => import("@/pages/github-callback"));

let pagesPreloaded = false;

function preloadPages() {
  const connection = (navigator as { connection?: { saveData?: boolean } })
    .connection;

  if (pagesPreloaded || connection?.saveData) return;
  pagesPreloaded = true;
  const run = () => {
    const pages = [
      loadDashboard,
      loadNodeHub,
      loadTunnel,
      loadForward,
      loadConfig,
    ];

    for (const load of pages) void load().catch(() => {});
  };

  window.setTimeout(() => {
    if ("requestIdleCallback" in window) window.requestIdleCallback(run);
    else run();
  }, 2000);
}

const defaultHomePath = () => "/dashboard";

const ProtectedRoute = ({
  children,
  useSimpleLayout = false,
  skipLayout = false,
}: {
  children: React.ReactNode;
  useSimpleLayout?: boolean;
  skipLayout?: boolean;
}) => {
  const isH5 = useH5Mode();
  const authenticated = isLoggedIn();
  const { pathname } = useLocation();

  if (!authenticated || !isAdmin()) {
    return <Navigate replace to="/" />;
  }

  const page = (
    <ErrorBoundary key={pathname}>
      <Suspense fallback={<PageLoadingState message="正在加载..." />}>
        {children}
      </Suspense>
    </ErrorBoundary>
  );

  if (skipLayout) {
    return page;
  }

  const Layout =
    isH5 && useSimpleLayout ? H5SimpleLayout : isH5 ? H5Layout : AdminLayout;

  return <Layout>{page}</Layout>;
};

const LoginRoute = () => {
  const authenticated = isLoggedIn() && isAdmin();
  const navigate = useNavigate();

  useEffect(() => {
    if (authenticated) {
      navigate(defaultHomePath(), { replace: true });
    }
  }, [authenticated, navigate]);

  if (authenticated) {
    return <Navigate replace to={defaultHomePath()} />;
  }

  return <IndexPage />;
};

function App() {
  const location = useLocation();
  const navigate = useNavigate();
  const { effectiveMode } = useThemeContext();

  useEffect(() => {
    if (isLoggedIn() && isAdmin()) preloadPages();
  }, [location.pathname]);

  useEffect(() => {
    const handleSessionUpdate = () => {
      if ((!isLoggedIn() || !isAdmin()) && location.pathname !== "/") {
        navigate("/", { replace: true });
      }
    };

    window.addEventListener(SESSION_UPDATED_EVENT, handleSessionUpdate);

    return () => {
      window.removeEventListener(SESSION_UPDATED_EVENT, handleSessionUpdate);
    };
  }, [location.pathname, navigate]);

  useEffect(() => {
    const updateBg = () => {
      const customBg =
        (effectiveMode === "dark"
          ? siteConfig.app_bg_image_dark
          : siteConfig.app_bg_image_light) || siteConfig.app_bg_image;

      const root = document.documentElement;
      const isImage =
        customBg.startsWith("http") ||
        customBg.startsWith("data:") ||
        customBg.startsWith("/") ||
        customBg.startsWith("blob:");
      const mode =
        !customBg || customBg === "theme" || customBg === "wallpaper"
          ? "plain"
          : "custom";

      root.classList.toggle("has-custom-bg", mode === "custom");
      root.classList.remove("has-theme-bg");
      if (mode === "custom") {
        root.style.setProperty(
          "--custom-bg-image",
          isImage ? `url(${customBg})` : "none",
        );
        root.style.setProperty(
          "--custom-bg-color",
          isImage ? "transparent" : customBg,
        );
      } else {
        root.style.removeProperty("--custom-bg-image");
        root.style.removeProperty("--custom-bg-color");
      }
    };

    updateBg();
    window.addEventListener("site-config-updated", updateBg);

    return () => {
      window.removeEventListener("site-config-updated", updateBg);
    };
  }, [effectiveMode]);

  useEffect(() => {
    document.title = siteConfig.name;

    void updateSiteConfig();

    const handleConfigUpdate = () => {
      void updateSiteConfig();
    };

    window.addEventListener("configUpdated", handleConfigUpdate);

    return () => {
      window.removeEventListener("configUpdated", handleConfigUpdate);
    };
  }, []);

  return (
    <Routes location={location}>
      <Route element={<LoginRoute />} path="/" />
      <Route
        element={
          <Suspense fallback={<PageLoadingState message="正在加载..." />}>
            <GithubCallbackPage />
          </Suspense>
        }
        path="/github-callback"
      />
      <Route
        element={
          <ProtectedRoute skipLayout={true}>
            <ChangePasswordPage />
          </ProtectedRoute>
        }
        path="/change-password"
      />
      <Route
        element={
          <ProtectedRoute>
            <DashboardPage />
          </ProtectedRoute>
        }
        path="/dashboard"
      />
      <Route
        element={
          <ProtectedRoute>
            <NodePage />
          </ProtectedRoute>
        }
        path="/node"
      />
      <Route
        element={
          <ProtectedRoute>
            <TunnelPage />
          </ProtectedRoute>
        }
        path="/tunnel"
      />
      <Route
        element={
          <ProtectedRoute>
            <ForwardPage />
          </ProtectedRoute>
        }
        path="/forward"
      />
      <Route
        element={
          <ProtectedRoute>
            <MonitorPage />
          </ProtectedRoute>
        }
        path="/monitor"
      />
      <Route
        element={
          <ProtectedRoute>
            <ProfilePage />
          </ProtectedRoute>
        }
        path="/profile"
      />
      <Route
        element={
          <ProtectedRoute useSimpleLayout={true}>
            <ConfigPage />
          </ProtectedRoute>
        }
        path="/config"
      />
      <Route
        element={
          <Navigate
            replace
            to={isLoggedIn() && isAdmin() ? defaultHomePath() : "/"}
          />
        }
        path="*"
      />
    </Routes>
  );
}

export default App;
