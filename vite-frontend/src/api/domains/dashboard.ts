import type { DashboardOverviewApiData } from "../types";

import Network from "../network";

// 首页概览：服务器与隧道的聚合数据
export const getDashboardOverview = () =>
  Network.post<DashboardOverviewApiData>("/dashboard/overview");
