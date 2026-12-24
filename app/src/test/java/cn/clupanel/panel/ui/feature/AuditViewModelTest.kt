package cn.clupanel.panel.ui.feature

import cn.clupanel.panel.data.AuditItem
import cn.clupanel.panel.data.AuditOpsPage
import cn.clupanel.panel.data.AuditTtyPage
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.TermLogItem
import cn.clupanel.panel.data.repo.AdminRepo
import cn.clupanel.panel.ui.feature.admin.AuditViewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test

private data class OpsQuery(val page: Int, val method: String, val path: String, val username: String)
private data class TtyQuery(val page: Int, val username: String)

private class FakeAdminRepo : AdminRepo() {
    val opsQueries = mutableListOf<OpsQuery>()
    val ttyQueries = mutableListOf<TtyQuery>()
    var delayMs = 0L

    override suspend fun auditOps(server: ServerInfo, page: Int, size: Int, method: String, path: String, username: String): AuditOpsPage {
        if (delayMs > 0) delay(delayMs)
        opsQueries += OpsQuery(page, method, path, username)
        return AuditOpsPage(items = listOf(AuditItem(id = page.toLong())), total = 100)
    }

    override suspend fun auditTty(server: ServerInfo, page: Int, size: Int, username: String): AuditTtyPage {
        if (delayMs > 0) delay(delayMs)
        ttyQueries += TtyQuery(page, username)
        return AuditTtyPage(items = emptyList<TermLogItem>(), total = 60)
    }
}

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class AuditViewModelTest {
    private val dispatcher = StandardTestDispatcher()
    private val server = ServerInfo(host = "https://example.test")

    @Before
    fun setUp() {
        Dispatchers.setMain(dispatcher)
    }

    @After
    fun tearDown() {
        Dispatchers.resetMain()
    }

    @Test
    fun draftFiltersOnlyApplyOnSearchAndPagingUsesAppliedFilters() = runTest(dispatcher) {
        val repo = FakeAdminRepo()
        val vm = AuditViewModel(server, repo)
        advanceUntilIdle()

        assertEquals(listOf(OpsQuery(1, "", "", "")), repo.opsQueries)

        vm.onDraftPathChange("/api/files")
        vm.onDraftUserChange("admin")
        advanceUntilIdle()
        assertEquals(1, repo.opsQueries.size) // 草稿变化不自动发请求

        vm.nextPage()
        advanceUntilIdle()
        assertEquals(OpsQuery(2, "", "", ""), repo.opsQueries.last()) // 翻页仍用已应用条件

        vm.search()
        advanceUntilIdle()
        assertEquals(OpsQuery(1, "", "/api/files", "admin"), repo.opsQueries.last()) // 查询重置回第 1 页

        vm.nextPage()
        advanceUntilIdle()
        assertEquals(OpsQuery(2, "", "/api/files", "admin"), repo.opsQueries.last())
    }

    @Test
    fun loadingGuardBlocksConcurrentPageFlipAndTtyUsesUsernameKey() = runTest(dispatcher) {
        val repo = FakeAdminRepo()
        val vm = AuditViewModel(server, repo)
        advanceUntilIdle()

        repo.delayMs = 200
        vm.nextPage()
        assertEquals(true, vm.ui.value.loading)
        vm.nextPage() // loading 中连点必须被忽略
        advanceUntilIdle()
        assertEquals(listOf(1, 2), repo.opsQueries.map { it.page })

        vm.onDraftUserChange("root")
        vm.selectTab(1)
        advanceUntilIdle()
        assertEquals(listOf(TtyQuery(1, "")), repo.ttyQueries) // 未点查询前 username 仍未应用

        vm.search()
        advanceUntilIdle()
        assertEquals(TtyQuery(1, "root"), repo.ttyQueries.last())
        assertEquals(2, repo.opsQueries.size) // 终端页请求不触发操作审计接口
    }
}
