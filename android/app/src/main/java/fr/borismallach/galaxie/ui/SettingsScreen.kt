package fr.borismallach.galaxie.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import fr.borismallach.galaxie.data.GalaxieApi
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

@Composable
fun SettingsScreen(
    api: GalaxieApi,
    palette: GalaxiePalette,
    sleepMinutesLeft: Int,
    onSetSleepTimer: (Int) -> Unit,
    onSelectTheme: (String) -> Unit,
    onLogout: () -> Unit
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var quality by remember { mutableStateOf(api.store.streamQuality) }
    var cacheSizeMb by remember { mutableStateOf(computeAudioCacheMb(context.cacheDir)) }
    var feedback by remember { mutableStateOf<String?>(null) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        feedback?.let { msg ->
            Surface(
                color = palette.pillLight,
                shape = RoundedCornerShape(10.dp),
                border = BorderStroke(1.dp, palette.accent),
                modifier = Modifier.fillMaxWidth()
            ) {
                Text(msg, style = MaterialTheme.typography.bodySmall, color = palette.fg, modifier = Modifier.padding(12.dp))
            }
        }

        // 1. Thème visuel
        SettingsSectionTitle("THÈME VISUEL", palette)
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            GalaxiePalettes.values.forEach { p ->
                val active = p.id == palette.id
                SettingsPill(
                    label = p.label,
                    active = active,
                    palette = palette,
                    modifier = Modifier.weight(1f),
                    onClick = { onSelectTheme(p.id) }
                )
            }
        }

        // 2. Globe 3D
        SettingsSectionTitle("GLOBE 3D", palette)
        var globeStyle by remember { mutableStateOf(api.store.globeStyle) }
        var globeGyro by remember { mutableStateOf(api.store.globeGyro) }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf(
                "classique" to "Classique",
                "spirale" to "Spirale",
                "spatial" to "Spatial",
                "organique" to "Organique"
            ).forEach { (id, label) ->
                SettingsPill(
                    label = label,
                    active = globeStyle == id,
                    palette = palette,
                    modifier = Modifier.weight(1f),
                    onClick = {
                        globeStyle = id
                        api.store.globeStyle = id
                    }
                )
            }
        }
        Surface(
            color = palette.surface,
            shape = RoundedCornerShape(12.dp),
            border = BorderStroke(1.dp, palette.border),
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp),
                verticalAlignment = androidx.compose.ui.Alignment.CenterVertically
            ) {
                Text(
                    "Parallaxe gyroscopique",
                    style = MaterialTheme.typography.bodyMedium,
                    color = palette.fg,
                    modifier = Modifier.weight(1f)
                )
                Switch(
                    checked = globeGyro,
                    onCheckedChange = {
                        globeGyro = it
                        api.store.globeGyro = it
                    }
                )
            }
        }

        // 3. Qualité audio (Streaming)
        SettingsSectionTitle("QUALITÉ AUDIO (STREAMING)", palette)
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("original" to "Original", "high" to "Haute", "medium" to "Normale").forEach { (id, label) ->
                SettingsPill(
                    label = label,
                    active = quality == id,
                    palette = palette,
                    modifier = Modifier.weight(1f),
                    onClick = {
                        quality = id
                        api.store.streamQuality = id
                        feedback = "Qualité streaming : $label (effective au prochain titre)"
                    }
                )
            }
        }

        // 3. Minuteur de veille (Sleep Timer)
        SettingsSectionTitle("MINUTEUR DE VEILLE (SLEEP TIMER)", palette)
        if (sleepMinutesLeft > 0) {
            Text("Arrêt automatique dans $sleepMinutesLeft min", style = MaterialTheme.typography.bodySmall, color = palette.accent)
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf(0 to "Off", 15 to "15m", 30 to "30m", 45 to "45m", 60 to "60m").forEach { (min, label) ->
                SettingsPill(
                    label = label,
                    active = (min == 0 && sleepMinutesLeft == 0) || (min > 0 && sleepMinutesLeft == min),
                    palette = palette,
                    modifier = Modifier.weight(1f),
                    onClick = {
                        onSetSleepTimer(min)
                        feedback = if (min == 0) "Minuteur de veille désactivé" else "Arrêt programmé dans $min min"
                    }
                )
            }
        }

        // 4. Cache audio hors-ligne (Media3)
        SettingsSectionTitle("STOCKAGE & CACHE AUDIO", palette)
        Surface(
            color = palette.surface,
            shape = RoundedCornerShape(12.dp),
            border = BorderStroke(1.dp, palette.border),
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("Cache audio local : %.1f Mo / 512 Mo".format(cacheSizeMb), style = MaterialTheme.typography.bodyMedium, color = palette.fg)
                OutlinedButton(
                    onClick = {
                        scope.launch {
                            withContext(Dispatchers.IO) {
                                File(context.cacheDir, "galaxie_audio_cache").deleteRecursively()
                            }
                            cacheSizeMb = computeAudioCacheMb(context.cacheDir)
                            feedback = "Cache audio vidé"
                        }
                    },
                    border = BorderStroke(1.dp, palette.border)
                ) {
                    Text("VIDER LE CACHE AUDIO", style = MaterialTheme.typography.labelMedium, color = palette.fg)
                }
            }
        }

        // 5. Bibliothèque (Scan serveur)
        SettingsSectionTitle("BIBLIOTHÈQUE SERVEUR", palette)
        Button(
            onClick = {
                scope.launch {
                    val res = withContext(Dispatchers.IO) { api.triggerScan() }
                    feedback = res.fold(
                        onSuccess = { "Scan de la bibliothèque lancé sur le serveur" },
                        onFailure = { "Scan refusé (${it.message ?: "droits admin requis"})" }
                    )
                }
            },
            shape = RoundedCornerShape(999.dp),
            colors = ButtonDefaults.buttonColors(containerColor = palette.pillDark, contentColor = palette.pillDarkFg),
            modifier = Modifier.fillMaxWidth()
        ) {
            Text("LANCER UN SCAN SERVEUR", style = MaterialTheme.typography.labelMedium)
        }

        // 6. Serveur & Compte
        SettingsSectionTitle("SERVEUR & COMPTE", palette)
        Surface(
            color = palette.surface,
            shape = RoundedCornerShape(12.dp),
            border = BorderStroke(1.dp, palette.border),
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(api.store.serverUrl, style = MaterialTheme.typography.bodyMedium, color = palette.fg)
                Text("Utilisateur : ${api.store.username}", style = MaterialTheme.typography.bodySmall, color = palette.muted)
                Text("Application : Galaxie Android v1.6.0 (Media3 + Android Auto)", style = MaterialTheme.typography.bodySmall, color = palette.muted)
                Spacer(Modifier.height(6.dp))
                OutlinedButton(onClick = onLogout, border = BorderStroke(1.dp, palette.border)) {
                    Text("DÉCONNEXION", style = MaterialTheme.typography.labelMedium, color = palette.fg)
                }
            }
        }
        Spacer(Modifier.height(24.dp))
    }
}

@Composable
private fun SettingsSectionTitle(label: String, palette: GalaxiePalette) {
    Text(label, style = MaterialTheme.typography.labelMedium, color = palette.muted)
}

@Composable
private fun SettingsPill(
    label: String,
    active: Boolean,
    palette: GalaxiePalette,
    modifier: Modifier = Modifier,
    onClick: () -> Unit
) {
    Surface(
        color = if (active) palette.pillDark else palette.pillLight,
        shape = RoundedCornerShape(999.dp),
        modifier = modifier.clickable(onClick = onClick)
    ) {
        Box(modifier = Modifier.padding(vertical = 10.dp), contentAlignment = androidx.compose.ui.Alignment.Center) {
            Text(
                label,
                color = if (active) palette.pillDarkFg else palette.fg,
                style = MaterialTheme.typography.labelMedium,
                maxLines = 1
            )
        }
    }
}

private fun computeAudioCacheMb(cacheRoot: File): Double {
    val dir = File(cacheRoot, "galaxie_audio_cache")
    if (!dir.exists()) return 0.0
    val bytes = dir.walkTopDown().filter { it.isFile }.sumOf { it.length() }
    return bytes.toDouble() / (1024.0 * 1024.0)
}
