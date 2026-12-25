package cn.clupanel.panel.core

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.api.decodeNodesJsonArray
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Test

class NodeDecodeTest {
    @Test
    fun wrappedNodeListUnwrapsNodeAndKeepsUniqueIds() {
        val raw = """
            {"code":0,"msg":"ok","data":[
              {"node":{"id":2,"name":"web-01","hostname":"srv1","os":"linux","arch":"amd64","ip":"10.0.0.2","version":"1.6.0","last_seen":"2026-01-01T12:00:00Z"},"online":true,"latest":{"cpu":12.5,"mem_pct":40.0}},
              {"node":{"id":3,"name":"db-01","hostname":"srv2","os":"linux","arch":"arm64","ip":"10.0.0.3"},"online":false}
            ]}
        """.trimIndent()
        val arr = (Http.json.parseToJsonElement(raw) as JsonObject)["data"] as JsonArray
        val nodes = decodeNodesJsonArray(arr)
        assertEquals(listOf(2L, 3L), nodes.map { it.id })
        assertEquals("web-01", nodes[0].name)
        assertEquals("10.0.0.3", nodes[1].ip)
    }
}
