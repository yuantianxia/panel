package cn.clupanel.panel.core.util

/** 纯函数校验器：与后端规则严格对齐，全部可单测。 */
object Validators {

    private val HOST_RE = Regex("""(\[[0-9a-fA-F:]+\]|[A-Za-z0-9.\-]+)""")
    private val INSTANCE_NAME_RE = Regex("""^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$""")
    private val HTTP_URL_RE = Regex("""^(https?)://([A-Za-z0-9.\-]+|\[[0-9a-fA-F:]+\])(?::([0-9]{1,5}))?/?$""")

    fun normalizeHost(input: String): String = input.trim().trimEnd('/')

    /** 面板地址格式：https://host[:port] 或 http://host[:port]，不支持路径/query。 */
    fun isValidServerUrl(input: String): Boolean {
        val m = HTTP_URL_RE.find(input.trim()) ?: return false
        val port = m.groupValues[3].toIntOrNull() ?: if (m.groupValues[3].isNotEmpty()) return false else null
        return port == null || port in 1..65535
    }

    fun validateServerUrl(input: String): String? = when {
        input.isBlank() -> "请填写面板地址"
        !input.trim().startsWith("http://") && !input.trim().startsWith("https://") -> "面板地址需以 http:// 或 https:// 开头"
        !isValidServerUrl(input) -> "面板地址格式不正确，需形如 https://IP:端口（不要带路径或参数）"
        else -> null
    }

    /** 与后端 appstore `nameRe = ^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$` 完全一致（3-40 位，首尾须字母数字）。 */
    fun isValidInstanceName(name: String): Boolean = INSTANCE_NAME_RE.matches(name.trim())

    fun instanceNameError(name: String): String? {
        val n = name.trim()
        return when {
            n.isEmpty() -> "请填写实例名称"
            !isValidInstanceName(n) -> "实例名需为 3-40 位小写字母/数字/短横线，且首尾不能为短横线"
            else -> null
        }
    }

    /** 密码长度策略：至少 8 位。 */
    fun passwordLengthError(pw: String): String? =
        if (pw.length < 8) "密码长度至少 8 位" else null

    /**
     * 告警规则表单校验（metric ∈ cpu|mem|disk|load1，op ∈ >|<）。
     * 返回 null 表示通过；否则返回中文错误文案（展示在对话框内部，避免被模态遮挡）。
     */
    fun alertRuleError(
        name: String,
        metric: String,
        op: String,
        threshold: String,
        durationMin: String,
        cooldownMin: String,
    ): String? {
        if (name.isBlank()) return "请填写规则名称"
        if (metric !in setOf("cpu", "mem", "disk", "load1")) return "不支持的监控指标"
        if (op !in setOf(">", "<")) return "请选择比较条件（> 或 <）"
        val th = threshold.trim().toDoubleOrNull() ?: return "阈值须为有效数字"
        if (th < 0 || th.isNaN() || th.isInfinite()) return "阈值不能为负数"
        if (metric in setOf("cpu", "mem", "disk") && th > 100) return "百分比指标的阈值需在 0~100 之间"
        val dur = durationMin.trim().toIntOrNull() ?: return "持续时间须为整数"
        if (dur !in 0..1440) return "持续时间需在 0~1440 分钟之间（0 表示立即触发）"
        val cd = cooldownMin.trim().toIntOrNull() ?: return "冷却时间须为整数"
        if (cd !in 0..10080) return "冷却时间需在 0~10080 分钟之间"
        return null
    }

    private val MONTH_NAMES = mapOf("jan" to 1, "feb" to 2, "mar" to 3, "apr" to 4, "may" to 5, "jun" to 6, "jul" to 7, "aug" to 8, "sep" to 9, "oct" to 10, "nov" to 11, "dec" to 12)
    private val DOW_NAMES = mapOf("sun" to 0, "mon" to 1, "tue" to 2, "wed" to 3, "thu" to 4, "fri" to 5, "sat" to 6)
    private val DESCRIPTORS = setOf("@yearly", "@annually", "@monthly", "@weekly", "@daily", "@midnight", "@hourly")

    /** robfig/cron 对齐：支持 @daily 等描述符、5 段或 6 段（可选秒）表达式；返回错误文案或 null（合法）。 */
    fun cronSpecError(spec: String): String? {
        val s = spec.trim()
        if (s.isEmpty()) return "请填写执行周期（Cron 表达式）"
        if (s.startsWith("@")) {
            return if (s.lowercase() in DESCRIPTORS) null else "不支持的快捷周期「$s」，支持 @daily/@hourly 等或 5 段表达式"
        }
        val fields = s.split(Regex("\\s+"))
        if (fields.size !in listOf(5, 6)) return "Cron 表达式需为 5 段（分 时 日 月 周）或 6 段（含秒）"
        val specs = if (fields.size == 6) listOf(
            FieldSpec("秒", 0, 59, emptyMap()),
            FieldSpec("分钟", 0, 59, emptyMap()),
            FieldSpec("小时", 0, 23, emptyMap()),
            FieldSpec("日", 1, 31, emptyMap(), allowQuestion = true),
            FieldSpec("月", 1, 12, MONTH_NAMES),
            FieldSpec("周", 0, 7, DOW_NAMES, allowQuestion = true),
        ) else listOf(
            FieldSpec("分钟", 0, 59, emptyMap()),
            FieldSpec("小时", 0, 23, emptyMap()),
            FieldSpec("日", 1, 31, emptyMap(), allowQuestion = true),
            FieldSpec("月", 1, 12, MONTH_NAMES),
            FieldSpec("周", 0, 7, DOW_NAMES, allowQuestion = true),
        )
        fields.forEachIndexed { idx, f ->
            fieldPartError(f, specs[idx])?.let { return "${specs[idx].label}字段：$it" }
        }
        return null
    }

    fun isValidCronSpec(spec: String): Boolean = cronSpecError(spec) == null

    private data class FieldSpec(
        val label: String,
        val min: Int,
        val max: Int,
        val names: Map<String, Int>,
        val allowQuestion: Boolean = false,
    )

    private fun tokenValue(token: String, spec: FieldSpec): Int? {
        val t = token.lowercase()
        spec.names[t]?.let { return it }
        val n = t.toIntOrNull() ?: return null
        // robfig 周日允许 0 或 7 表示周日；day-of-week 范围 0..7 已覆盖
        return if (n in spec.min..spec.max) n else null
    }

    private fun fieldPartError(field: String, spec: FieldSpec): String? {
        if (field.isEmpty()) return "不能为空"
        if (spec.allowQuestion && field == "?") return null
        for (part in field.split(',')) {
            if (part.isEmpty()) return "列表项不能为空"
            val stepSplit = part.split('/')
            if (stepSplit.size > 2) return "步进格式错误（$part）"
            if (stepSplit.size == 2) {
                val step = stepSplit[1].toIntOrNull() ?: return "步长须为数字（$part）"
                if (step < 1) return "步长需 ≥ 1（$part）"
            }
            val base = stepSplit[0]
            if (base == "*" || (spec.allowQuestion && base == "?")) continue
            val rangeSplit = base.split('-')
            if (rangeSplit.size > 2) return "区间格式错误（$base）"
            val lo = tokenValue(rangeSplit[0], spec) ?: return "数值需在 ${spec.min}~${spec.max} 之间（$base）"
            if (rangeSplit.size == 2) {
                val hi = tokenValue(rangeSplit[1], spec) ?: return "区间上限需在 ${spec.min}~${spec.max} 之间（$base）"
                if (lo > hi) return "区间起点不能大于终点（$base）"
            }
        }
        return null
    }
}
