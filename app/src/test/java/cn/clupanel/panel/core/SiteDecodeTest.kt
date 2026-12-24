package cn.clupanel.panel.core

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.api.decodeSitesJsonArray
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SiteDecodeTest {
    @Test
    fun wrappedBackendPayloadParsesRealIdsWithoutAllZeroCollision() {
        // 与 internal/modules/website/website.go m.list 返回结构一致：[{"site": {...}, "conf_exists": true}]
        val raw = """
            {"code":0,"msg":"ok","data":[
              {"site":{"id":3,"name":"blog.example.com","type":"proxy","root":"/www/blog","upstream":"http://127.0.0.1:8080","domains":"blog.example.com","sub_type":"proxy","force_https":true,"enabled":true,"system":false},"conf_exists":true},
              {"site":{"id":4,"name":"shop.example.com","type":"static","root":"/www/shop","domains":"shop.example.com www.shop.example.com","enabled":false,"system":false},"conf_exists":false}
            ]}
        """.trimIndent()

        val root = Http.json.parseToJsonElement(raw) as JsonObject
        val arr = root["data"] as JsonArray
        val sites = decodeSitesJsonArray(arr)

        assertEquals(2, sites.size)
        assertEquals(listOf(3L, 4L), sites.map { it.id })
        assertEquals(2, sites.map { it.id }.toSet().size) // 绝不出现全部 id=0 导致 LazyColumn 重复 key 崩溃
        assertEquals("blog.example.com", sites[0].name)
        assertTrue(sites[0].force_https)
        assertEquals("shop.example.com www.shop.example.com", sites[1].domains)
        assertTrue(!sites[1].enabled)
    }

    @Test
    fun flatAndMalformedElementsAreHandledSafely() {
        val arr = Http.json.parseToJsonElement(
            """[{"id":9,"name":"flat.test","domains":"a.com"}, {"unexpected":1}, null]"""
        ) as JsonArray
        val sites = decodeSitesJsonArray(arr)
        assertEquals(1, sites.size)
        assertEquals(9L, sites[0].id)
        assertEquals("flat.test", sites[0].name)
    }
}
