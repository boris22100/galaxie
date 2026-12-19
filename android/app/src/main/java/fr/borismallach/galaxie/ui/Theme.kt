package fr.borismallach.galaxie.ui

import androidx.compose.material3.Typography
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

data class GalaxiePalette(
    val id: String,
    val label: String,
    val bg: Color,
    val surface: Color,
    val border: Color,
    val fg: Color,
    val muted: Color,
    val pillLight: Color,
    val pillDark: Color,
    val pillDarkFg: Color,
    val accent: Color,
    val isDark: Boolean
)

val GalaxiePalettes = mapOf(
    "bowiz" to GalaxiePalette(
        id = "bowiz", label = "BoWiz",
        bg = Color(0xFF0B222A), surface = Color(0xFF0F2A34), border = Color(0xFF1D4452),
        fg = Color(0xFFE6F4F1), muted = Color(0xFF7FA6B0),
        pillLight = Color(0xFF133542), pillDark = Color(0xFF2DD4BF), pillDarkFg = Color(0xFF071A20),
        accent = Color(0xFF34D399), isDark = true
    ),
    "clever" to GalaxiePalette(
        id = "clever", label = "Clever",
        bg = Color(0xFF14171D), surface = Color(0xFF181C24), border = Color(0xFF2A303C),
        fg = Color(0xFFEEF1F5), muted = Color(0xFF9AA3B2),
        pillLight = Color(0xFF232834), pillDark = Color(0xFFE5534B), pillDarkFg = Color(0xFFFFFFFF),
        accent = Color(0xFF3B82F6), isDark = true
    ),
    "dark" to GalaxiePalette(
        id = "dark", label = "Sombre",
        bg = Color(0xFF0C0D10), surface = Color(0xFF12141A), border = Color(0xFF262934),
        fg = Color(0xFFF3F4F6), muted = Color(0xFF9CA3AF),
        pillLight = Color(0xFF1E212B), pillDark = Color(0xFFF3F4F6), pillDarkFg = Color(0xFF0C0D10),
        accent = Color(0xFFFFFFFF), isDark = true
    ),
    "light" to GalaxiePalette(
        id = "light", label = "Clair",
        bg = Color(0xFFFFFFFF), surface = Color(0xFFF7F7F8), border = Color(0xFFE5E5E5),
        fg = Color(0xFF111111), muted = Color(0xFF666666),
        pillLight = Color(0xFFEBEBEB), pillDark = Color(0xFF111111), pillDarkFg = Color(0xFFFFFFFF),
        accent = Color(0xFF111111), isDark = false
    )
)

val MonoTypography = Typography(
    headlineMedium = TextStyle(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 20.sp, letterSpacing = 2.sp),
    titleMedium = TextStyle(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 15.sp, letterSpacing = 1.sp),
    bodyMedium = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 13.sp),
    bodySmall = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 11.sp),
    labelMedium = TextStyle(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 11.sp, letterSpacing = 0.8.sp)
)

fun formatDuration(ms: Long): String {
    if (ms <= 0L) return "0:00"
    val totalSec = ms / 1000
    val min = totalSec / 60
    val sec = totalSec % 60
    return "%d:%02d".format(min, sec)
}
