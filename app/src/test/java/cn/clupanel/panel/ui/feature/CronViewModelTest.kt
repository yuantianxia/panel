package cn.clupanel.panel.ui.feature

import cn.clupanel.panel.data.PageResp
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.Task
import cn.clupanel.panel.data.TaskLog
import cn.clupanel.panel.data.repo.CronRepo
import cn.clupanel.panel.ui.feature.cron.CronViewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

private class FakeCronRepo : CronRepo() {
    var listCalls = 0
    var createCalls = 0
    val logPages = mutableListOf<Int>()

    override suspend fun list(server: ServerInfo): List<Task> {
        listCalls++
        return listOf(Task(id = 7, name = "备份", spec = "0 3 * * *", command = "echo ok", enabled = true))
    }

    override suspend fun create(server: ServerInfo, name: String, spec: String, command: String): Task? {
        createCalls++
        return Task(id = 99, name = name, spec = spec, command = command)
    }

    override suspend fun logs(server: ServerInfo, id: Long, page: Int, size: Int): PageResp<TaskLog> {
        logPages += page
        return PageResp(total = 50, items = listOf(TaskLog(id = page.toLong(), task_id = id)))
    }
}

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class CronViewModelTest {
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
    fun invalidCronSpecBlocksSubmitWithoutNetworkCall() = runTest(dispatcher) {
        val repo = FakeCronRepo()
        val vm = CronViewModel(server, repo)
        advanceUntilIdle()

        vm.openCreate()
        vm.onCreateName("备份任务")
        vm.onCreateCmd("echo hi")
        vm.onCreateSpec("not-a-cron")
        vm.submitCreate()
        advanceUntilIdle()

        assertNotNull(vm.ui.value.dialogErr)
        assertEquals(0, repo.createCalls)
        assertEquals(true, vm.ui.value.createBusy.not())
    }

    @Test
    fun closeCreateResetsSpecAndFieldsToDefault() = runTest(dispatcher) {
        val repo = FakeCronRepo()
        val vm = CronViewModel(server, repo)
        advanceUntilIdle()

        vm.openCreate()
        vm.onCreateName("临时任务")
        vm.onCreateSpec("*/5 * * * *")
        vm.onCreateCmd("ls")
        vm.closeCreate()

        val s = vm.ui.value
        assertFalse(s.createOpen)
        assertEquals("0 3 * * *", s.nSpec)
        assertEquals("", s.nName)
        assertEquals("", s.nCmd)
        assertNull(s.dialogErr)
    }

    @Test
    fun openingAndPagingLogsDoesNotReloadTaskList() = runTest(dispatcher) {
        val repo = FakeCronRepo()
        val vm = CronViewModel(server, repo)
        advanceUntilIdle()
        assertEquals(1, repo.listCalls)

        val task = vm.ui.value.tasks!!.first()
        vm.openLogs(task)
        advanceUntilIdle()
        assertEquals(1, vm.ui.value.logs?.page)
        assertFalse(vm.ui.value.logs!!.loading)

        vm.nextLogPage()
        advanceUntilIdle()

        assertEquals(listOf(1, 2), repo.logPages)
        assertEquals(2, vm.ui.value.logs?.page)
        assertEquals(1, repo.listCalls)

        vm.closeLogs()
        assertNull(vm.ui.value.logs)
    }
}
