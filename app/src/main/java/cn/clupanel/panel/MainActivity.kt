// MainActivity.kt —— 单 Activity 入口：生物识别锁门 + clupanel:// 深链统一投递 SessionManager。
package cn.clupanel.panel

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.biometric.BiometricManager
import androidx.biometric.BiometricPrompt
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Fingerprint
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.fragment.app.FragmentActivity
import cn.clupanel.panel.core.session.SessionManager
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.ui.navigation.AppNavHost
import cn.clupanel.panel.ui.theme.AppTheme

class MainActivity : FragmentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        ServerStore.init(this)
        enableEdgeToEdge()
        SessionManager.onDeepLink(intent?.dataString)
        setContent {
            AppTheme {
                LockGate {
                    AppNavHost()
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        SessionManager.onDeepLink(intent.dataString)
    }
}

private fun promptBiometricUnlock(ctx: Context, onSuccess: () -> Unit) {
    val activity = ctx as? FragmentActivity ?: return
    val prompt = BiometricPrompt(activity, ContextCompat.getMainExecutor(activity), object : BiometricPrompt.AuthenticationCallback() {
        override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
            onSuccess()
        }
    })
    prompt.authenticate(
        BiometricPrompt.PromptInfo.Builder()
            .setTitle("解锁云枢面板")
            .setSubtitle("验证指纹或锁屏凭据以继续")
            .setAllowedAuthenticators(
                BiometricManager.Authenticators.BIOMETRIC_WEAK or BiometricManager.Authenticators.DEVICE_CREDENTIAL,
            )
            .build(),
    )
}

/** 生物识别门：设置开启后冷启动验证指纹/锁屏凭据解锁。 */
@Composable
private fun LockGate(content: @Composable () -> Unit) {
    val ctx = LocalContext.current
    val needBio = remember { ServerStore.bioEnabled() }
    var unlocked by remember { mutableStateOf(!needBio) }

    LaunchedEffect(Unit) {
        if (!unlocked) promptBiometricUnlock(ctx) { unlocked = true }
    }

    if (unlocked) {
        content()
    } else {
        Column(
            modifier = Modifier.fillMaxSize().padding(32.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Icon(Icons.Outlined.Fingerprint, contentDescription = null, modifier = Modifier.size(64.dp), tint = MaterialTheme.colorScheme.primary)
            Spacer(Modifier.height(16.dp))
            Text("云枢面板已锁定", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(20.dp))
            Button(onClick = { promptBiometricUnlock(ctx) { unlocked = true } }) { Text("立即解锁") }
        }
    }
}
