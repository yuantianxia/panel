package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*

object DashboardApi {
    /** 仪表盘摘要：nodeId > 0 时经 ?node=<id> 查远程节点监控；不带 since，返回完整最近 120 点。 */
    suspend fun summary(c: PanelClient, nodeId: Long? = null): DashboardSummary {
        val q = if (nodeId != null && nodeId > 0) listOf("node" to nodeId.toString()) else emptyList()
        return c.request<DashboardSummary>("GET", "/api/dashboard/summary", query = q) ?: DashboardSummary()
    }

    suspend fun traffic(c: PanelClient, nodeId: Long? = null): TrafficResult {
        val q = if (nodeId != null) listOf("node" to nodeId.toString()) else emptyList()
        return c.request<TrafficResult>("GET", "/api/dashboard/traffic", query = q) ?: TrafficResult()
    }
}
