import { useState } from "react";

import { AnimatedPage } from "@/components/animated-page";
import { PageHeader } from "@/components/page-kit";
import { useI18n } from "@/i18n";
import NodePage from "@/pages/node";
import { NodeMonitorDetail } from "@/pages/monitor";

/** Servers and per-server monitoring. */
export default function NodeHubPage() {
  const { t } = useI18n();
  const [monitorNode, setMonitorNode] = useState<number | null>(null);

  return (
    <AnimatedPage className="px-4 py-6 lg:px-10 lg:py-8">
      <PageHeader
        description={t("装了 Agent 的服务器：实时状态、监控和管理都在这里")}
        title={t("服务器")}
      />
      {monitorNode !== null && (
        <NodeMonitorDetail
          key={monitorNode}
          nodeId={monitorNode}
          onBack={() => setMonitorNode(null)}
        />
      )}
      <div className={monitorNode !== null ? "hidden" : ""}>
        <NodePage
          embedded
          active={monitorNode === null}
          onOpenMonitor={setMonitorNode}
        />
      </div>
    </AnimatedPage>
  );
}
