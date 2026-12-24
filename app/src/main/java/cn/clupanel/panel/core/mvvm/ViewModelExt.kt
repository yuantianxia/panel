package cn.clupanel.panel.core.mvvm

import androidx.compose.runtime.Composable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewmodel.compose.viewModel

/** 简洁安全的带参 ViewModel 获取器：screenViewModel("cron-${server.host}") { CronViewModel(server) }。 */
@Composable
inline fun <reified VM : ViewModel> screenViewModel(key: String? = null, crossinline creator: () -> VM): VM =
    viewModel(key = key, factory = object : ViewModelProvider.Factory {
        @Suppress("UNCHECKED_CAST")
        override fun <T : ViewModel> create(modelClass: Class<T>): T = creator() as T
    })
