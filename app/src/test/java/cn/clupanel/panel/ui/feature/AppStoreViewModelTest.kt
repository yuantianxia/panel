package cn.clupanel.panel.ui.feature

import cn.clupanel.panel.data.ApiException
import cn.clupanel.panel.data.AppInUseException
import cn.clupanel.panel.data.AppInst
import cn.clupanel.panel.data.AppTemplate
import cn.clupanel.panel.data.InstalledApp
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.AppStoreRepo
import cn.clupanel.panel.ui.feature.store.AppStoreViewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

private class FakeAppStoreRepo : AppStoreRepo() {
    val item = InstalledApp(app = AppInst(id = 11, name = "Nginx", app_key = "nginx"))
    var uninstallError: Throwable? = null
    val uninstallCalls = mutableListOf<Triple<Long, Boolean, Boolean>>()

    override suspend fun templates(server: ServerInfo): List<AppTemplate> = emptyList()

    override suspend fun installedApps(server: ServerInfo): List<InstalledApp> = listOf(item)

    override suspend fun uninstallApp(server: ServerInfo, id: Long, force: Boolean, removeData: Boolean) {
        uninstallCalls += Triple(id, force, removeData)
        uninstallError?.let { throw it }
    }
}

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class AppStoreViewModelTest {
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
    fun plainApiFailureDoesNotOfferStrongUninstallAndResetsBusy() = runTest(dispatcher) {
        val repo = FakeAppStoreRepo()
        val vm = AppStoreViewModel(server, repo)
        advanceUntilIdle()

        val target = vm.uiState.value.installed.first()
        vm.openUninstall(target)
        repo.uninstallError = ApiException(500, "依赖检查接口异常")
        vm.confirmUninstall()
        assertEquals(setOf(11L), vm.uiState.value.busyIds) // 发起后立即占用该行 busyIds
        advanceUntilIdle()

        val s = vm.uiState.value
        assertNull(s.strongUninstallTarget)
        assertNull(s.uninstallTarget)
        assertEquals("依赖检查接口异常", s.err)
        assertEquals(emptySet<Long>(), s.busyIds)
        assertEquals(listOf(Triple(11L, false, false)), repo.uninstallCalls)
    }

    @Test
    fun appInUseExceptionTriggersStrongUninstallThenForceCall() = runTest(dispatcher) {
        val repo = FakeAppStoreRepo()
        val vm = AppStoreViewModel(server, repo)
        advanceUntilIdle()

        val target = vm.uiState.value.installed.first()
        vm.openUninstall(target)
        vm.setUninstallRemoveData(true)
        repo.uninstallError = AppInUseException("面板正在使用 Nginx，需要强制卸载")
        vm.confirmUninstall()
        advanceUntilIdle()

        assertEquals(target, vm.uiState.value.strongUninstallTarget)
        assertEquals(true, vm.uiState.value.strongRemoveData)
        assertEquals(emptySet<Long>(), vm.uiState.value.busyIds)

        repo.uninstallError = null
        vm.confirmStrongUninstall()
        advanceUntilIdle()

        val s = vm.uiState.value
        assertNull(s.strongUninstallTarget)
        assertEquals(emptySet<Long>(), s.busyIds)
        assertEquals(
            listOf(Triple(11L, false, true), Triple(11L, true, true)),
            repo.uninstallCalls,
        )
    }

    @Test
    fun concurrentRowActionsKeepIndependentBusyIds() = runTest(dispatcher) {
        val repo = object : AppStoreRepo() {
            override suspend fun templates(server: ServerInfo) = emptyList<AppTemplate>()
            override suspend fun installedApps(server: ServerInfo) = listOf(
                InstalledApp(app = AppInst(id = 1, name = "A")),
                InstalledApp(app = AppInst(id = 2, name = "B")),
            )
            override suspend fun appAction(server: ServerInfo, id: Long, action: String) {
                kotlinx.coroutines.delay(100)
            }
        }
        val vm = AppStoreViewModel(server, repo)
        advanceUntilIdle()

        vm.requestAppAction(vm.uiState.value.installed[0], "start")
        vm.requestAppAction(vm.uiState.value.installed[1], "start")
        assertEquals(setOf(1L, 2L), vm.uiState.value.busyIds)

        advanceUntilIdle()
        assertEquals(emptySet<Long>(), vm.uiState.value.busyIds)
    }
}
