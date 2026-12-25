package cn.clupanel.panel.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * 云枢面板品牌徽标：与 Web 侧边栏「蓝底白字（云）」及桌面启动图标同源。
 * 品牌蓝圆角方块 + 几何白「云」线条。
 */
@Composable
fun BrandLogo(size: Dp = 40.dp, modifier: Modifier = Modifier) {
    Box(
        modifier = modifier
            .size(size)
            .clip(RoundedCornerShape(size * 0.23f))
            .background(Brush.linearGradient(listOf(Color(0xFF3B82F6), Color(0xFF2563EB), Color(0xFF1D4ED8)))),
    ) {
        androidx.compose.foundation.Canvas(Modifier.size(size)) {
            val s = this.size.width / 108f
            val stroke = Stroke(width = 5.2f * s, cap = StrokeCap.Round, join = StrokeJoin.Round)
            drawLine(Color.White, Offset(40f * s, 38f * s), Offset(68f * s, 38f * s), stroke.width, cap = stroke.cap)
            drawLine(Color.White, Offset(29f * s, 48.5f * s), Offset(79f * s, 48.5f * s), stroke.width, cap = stroke.cap)
            val fold = Path().apply {
                moveTo(53.5f * s, 49.5f * s)
                lineTo(42.5f * s, 70f * s)
                lineTo(71.5f * s, 70f * s)
            }
            drawPath(fold, Color.White, style = stroke)
            drawLine(Color.White, Offset(59f * s, 55f * s), Offset(65f * s, 63.5f * s), stroke.width, cap = stroke.cap)
        }
    }
}
