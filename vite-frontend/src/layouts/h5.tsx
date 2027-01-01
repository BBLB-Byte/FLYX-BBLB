import {
  ArrowLeftRight,
  LayoutGrid,
  Link2,
  Menu,
  Server,
} from "lucide-react";
import React from "react";
import { useNavigate, useLocation } from "react-router-dom";

import { BrandLogo } from "@/components/brand-logo";
import { siteConfig } from "@/config/site";
import { useRouteTransition } from "@/hooks/useRouteTransition";
import { useScrollTopOnPathChange } from "@/hooks/useScrollTopOnPathChange";
import { useI18n } from "@/i18n";

interface TabItem {
  path: string;
  label: string;
  icon: React.ReactNode;
}

const tabItems: TabItem[] = [
  {
    path: "/dashboard",
    label: "概览",
    icon: <LayoutGrid className="h-5 w-5" strokeWidth={1.75} />,
  },
  {
    path: "/node",
    label: "服务器",
    icon: <Server className="h-5 w-5" strokeWidth={1.75} />,
  },
  {
    path: "/forward",
    label: "转发",
    icon: <ArrowLeftRight className="h-5 w-5" strokeWidth={1.75} />,
  },
  {
    path: "/tunnel",
    label: "隧道",
    icon: <Link2 className="h-5 w-5" strokeWidth={1.75} />,
  },
  {
    path: "/profile",
    label: "更多",
    icon: <Menu className="h-5 w-5" strokeWidth={1.75} />,
  },
];

export default function H5Layout({ children }: { children: React.ReactNode }) {
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useI18n();

  useScrollTopOnPathChange();
  const transition = useRouteTransition();

  return (
    <div className="h5-shell flex flex-col min-h-screen bg-mesh-gradient">
      <header className="h-14 safe-top flex-shrink-0 flex items-center justify-between px-4 relative z-10">
        <div className="flex items-center gap-2">
          <BrandLogo size={20} />
          <h1 className="text-sm font-bold text-foreground">
            {siteConfig.name}
          </h1>
        </div>

        <div className="flex items-center gap-2" />
      </header>

      <main className="flex-1 overflow-x-clip">
        <div key={location.pathname} className={transition}>
          {children}
        </div>
      </main>

      <div aria-hidden className="h-[calc(5rem+var(--safe-area-bottom))]" />

      <nav className="fixed inset-x-3 bottom-[calc(0.5rem+var(--safe-area-bottom))] z-30 flex h-[3.75rem] items-center gap-0.5 rounded-[1.75rem] border border-divider bg-content1 p-1 shadow-[0_6px_24px_rgba(0,0,0,0.08)] dark:bg-default-50 dark:shadow-none">
        {tabItems.map((item) => {
          const isActive =
            location.pathname === item.path ||
            (item.path === "/profile" &&
              ["/config", "/profile"].includes(location.pathname));

          return (
            <button
              key={item.path}
              className={`flex h-full min-w-0 flex-1 flex-col items-center justify-center rounded-3xl transition-colors duration-200 active:scale-95 ${
                isActive
                  ? "bg-default-100 text-foreground dark:bg-default-200"
                  : "text-default-500 hover:text-foreground"
              }`}
              onClick={() => navigate(item.path)}
            >
              <div className="mb-0.5 flex-shrink-0">{item.icon}</div>
              <span className="max-w-full truncate px-1 text-[11px] font-medium">
                {t(item.label)}
              </span>
            </button>
          );
        })}
      </nav>
    </div>
  );
}
