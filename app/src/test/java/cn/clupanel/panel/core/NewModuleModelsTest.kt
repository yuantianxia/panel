package cn.clupanel.panel.core

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.api.DnsLogPage
import cn.clupanel.panel.data.api.DnsRecord
import cn.clupanel.panel.data.api.McServerItem
import cn.clupanel.panel.data.api.TunnelScanResult
import cn.clupanel.panel.data.api.VirtCheckResult
import cn.clupanel.panel.data.api.VirtInstance
import cn.clupanel.panel.data.api.VirtTask
import cn.clupanel.panel.data.api.VulnFinding
import cn.clupanel.panel.data.api.VulnSummaryResp
import kotlinx.serialization.decodeFromString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NewModuleModelsTest {
    @Test
    fun virtCheckAndInstanceAndTaskDecode() {
        val check = Http.json.decodeFromString<VirtCheckResult>(
            """{"host":{"cpu":8,"mem_total_gb":15.6,"disk_total_gb":100.0,"disk_free_gb":42.5,"os_id":"ubuntu","os_ver":"24.04","os_major":24,"os_pretty":"Ubuntu 24.04 LTS","kvm_dev":true,"user_ns":true,"cgroup_mounted":true,"subuid":true},"max_instance":{"cpu":4,"mem_gb":8.0,"disk_gb":50.0},"max_tier":4,"installed_count":1,"installed":["kvm"],"allocable_mem_gb":10.5,"reserve_gb":5.1,"running_vm_mem_gb":2.0,"engines":[{"kind":"kvm","name":"KVM","display":true,"usable":true,"installed":true,"state":"active","version":"8.2","installed_count":1}]}"""
        )
        assertEquals(8, check.host.cpu)
        assertEquals(15.6, check.host.mem_total_gb, 0.001)
        assertTrue(check.engines.first().usable)

        val inst = Http.json.decodeFromString<VirtInstance>(
            """{"id":12,"engine":"kvm","engine_name":"KVM","type":"vm","name":"win11","uuid":"u-1","vcpu":4,"memory_mb":4096,"disk_gb":80,"status":"running","ips":["192.168.1.50"],"os":"Windows","updated_at":"2026-01-01T00:00:00Z"}"""
        )
        assertEquals(12L, inst.id)
        assertEquals(listOf("192.168.1.50"), inst.ips)

        val task = Http.json.decodeFromString<VirtTask>(
            """{"id":"t7","action":"start","target":"win11","status":"running","step":"启动中","progress":35,"logs":["step1"],"start_at":"2026-01-01T00:00:00Z"}"""
        )
        assertEquals("t7", task.id)
        assertEquals(35, task.progress)
    }

    @Test
    fun vulnSummaryNullableAndCveIdsFlexible() {
        val s = Http.json.decodeFromString<VulnSummaryResp>("""{"scan":null,"ai_ready":false,"ignored_count":2}""")
        assertNull(s.scan)
        assertEquals(2, s.ignored_count)

        val str = Http.json.decodeFromString<VulnFinding>("""{"id":1,"component":"openssh","cve_ids":"CVE-2024-1, CVE-2024-2","severity":"high","cvss":9.8}""")
        val arr = Http.json.decodeFromString<VulnFinding>("""{"id":2,"component":"curl","cve_ids":["CVE-2024-3","CVE-2024-4"],"severity":"medium","cvss":6.5}""")
        assertEquals("CVE-2024-1, CVE-2024-2", str.cve_ids)
        assertEquals("CVE-2024-3, CVE-2024-4", arr.cve_ids)
    }

    @Test
    fun dnsRecordIdAndLogPageDecode() {
        val r1 = Http.json.decodeFromString<DnsRecord>("""{"id":"rec-abc","name":"a.example.com","type":"A","value":"1.2.3.4","ttl":600}""")
        val r2 = Http.json.decodeFromString<DnsRecord>("""{"id":98765,"name":"b.example.com","type":"A","value":"1.2.3.5","ttl":300}""")
        assertEquals("rec-abc", r1.id)
        assertEquals("98765", r2.id)

        val page = Http.json.decodeFromString<DnsLogPage>(
            """{"items":[{"id":5,"site":"blog","domain":"blog.example.com","provider":"cloudflare","record_type":"A","value":"1.2.3.4","action":"create","status":"success","message":"ok","created_at":"2026-01-01T00:00:00Z"}],"total":120,"limit":20,"offset":0}"""
        )
        assertEquals(120L, page.total)
        assertEquals("blog.example.com", page.items.first().domain)
    }

    @Test
    fun tunnelScanAndMcItemDecode() {
        val scan = Http.json.decodeFromString<TunnelScanResult>(
            """{"items":[{"id":"system:frpc.service","tool":"frpc","tool_name":"FRP 客户端","name":"frpc.service","source":"system","service":"frpc.service","restart_kind":"systemd","config_dir":"/etc/frp","config_files":["/etc/frp/frpc.toml"],"status":"active","manageable":true,"read_only":false,"primary":false}],"count":1,"scanned_at":1735689600}"""
        )
        assertEquals("system:frpc.service", scan.items.first().id)
        assertEquals(1735689600L, scan.scanned_at)
        assertEquals(listOf("/etc/frp/frpc.toml"), scan.items.first().config_files)

        val item = Http.json.decodeFromString<McServerItem>(
            """{"server":{"id":3,"name":"survival","core":"paper","mc_version":"1.21.4","port":25565,"min_mem":1024,"max_mem":4096,"status":"running"},"running":true,"uptime":3600,"pid":1234,"task":null}"""
        )
        assertEquals("paper", item.server.core)
        assertEquals(3600L, item.uptime)
        assertTrue(item.running)
    }
}
