package cn.clupanel.panel.core

import cn.clupanel.panel.core.util.Validators
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class ValidatorsTest {
    @Test
    fun serverUrlValidationMatchesHostPortShape() {
        assertNull(Validators.validateServerUrl("https://192.168.1.10:27958"))
        assertNull(Validators.validateServerUrl("http://panel.example.com:8888/"))
        assertNull(Validators.validateServerUrl("https://panel.example.com"))
        assertNotNull(Validators.validateServerUrl("192.168.1.10:8888"))
        assertNotNull(Validators.validateServerUrl("https://abc/path"))
        assertNotNull(Validators.validateServerUrl("https://abc?x=1"))
        assertNotNull(Validators.validateServerUrl("https://abc:99999"))
        assertNotNull(Validators.validateServerUrl("https://abc:0"))
        assertNull(Validators.validateServerUrl("https://[2001:db8::1]:8888"))
    }

    @Test
    fun instanceNameMatchesBackendRule() {
        assertNull(Validators.instanceNameError("nginx-1"))
        assertNotNull(Validators.instanceNameError("ab"))
        assertNotNull(Validators.instanceNameError("-abc"))
        assertNotNull(Validators.instanceNameError("abc-"))
        assertNotNull(Validators.instanceNameError("Nginx"))
        assertNotNull(Validators.instanceNameError("a".repeat(41)))
        assertNull(Validators.instanceNameError("a".repeat(40)))
    }

    @Test
    fun cronSpecValidationCovers5And6FieldsAndDescriptors() {
        assertNull(Validators.cronSpecError("0 3 * * *"))
        assertNull(Validators.cronSpecError("*/5 0-6/2 * * 1-5"))
        assertNull(Validators.cronSpecError("0 0 3 * * *"))
        assertNull(Validators.cronSpecError("@daily"))
        assertNull(Validators.cronSpecError("0 0 * * MON-FRI"))
        assertNotNull(Validators.cronSpecError("61 * * * *"))
        assertNotNull(Validators.cronSpecError("5-2 * * * *"))
        assertNotNull(Validators.cronSpecError("*/0 * * * *"))
        assertNotNull(Validators.cronSpecError("1 2 3"))
        assertNotNull(Validators.cronSpecError("@every-5s"))
    }

    @Test
    fun alertAndPasswordRules() {
        assertNull(Validators.alertRuleError("CPU 过高", "cpu", ">", "85", "3", "30"))
        assertNotNull(Validators.alertRuleError("CPU 过高", "cpu", ">", "120", "3", "30"))
        assertNull(Validators.alertRuleError("负载高", "load1", ">", "120", "0", "5"))
        assertNotNull(Validators.alertRuleError("CPU", "cpu", ">", "abc", "1", "10"))
        assertNotNull(Validators.alertRuleError("CPU", "cpu", ">", "80", "-1", "10"))
        assertNotNull(Validators.passwordLengthError("1234567"))
        assertNull(Validators.passwordLengthError("12345678"))
    }
}
