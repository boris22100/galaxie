package fr.borismallach.galaxie.ui

import android.net.Uri
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import coil.ImageLoader
import coil.compose.AsyncImage
import fr.borismallach.galaxie.data.GalaxieApi
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FullPlayerSheet(
    api: GalaxieApi,
    controller: MediaController,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    isPlaying: Boolean,
    title: String,
    artist: String,
    artUri: Uri?,
    onDismiss: () -> Unit
) {
    val scope = rememberCoroutineScope()
    var subTab by remember { mutableIntStateOf(0) } // 0 = Lecteur, 1 = Paroles, 2 = File
    var positionMs by remember { mutableLongStateOf(controller.currentPosition.coerceAtLeast(0L)) }
    var durationMs by remember { mutableLongStateOf(controller.duration.coerceAtLeast(0L)) }
    var shuffleEnabled by remember { mutableStateOf(controller.shuffleModeEnabled) }
    var repeatMode by remember { mutableIntStateOf(controller.repeatMode) }
    var lyricsText by remember { mutableStateOf<String?>(null) }
    var favFeedback by remember { mutableStateOf(false) }

    val currentMediaId = controller.currentMediaItem?.mediaId ?: ""
    val currentTrackId = currentMediaId.removePrefix("track:").toLongOrNull()

    LaunchedEffect(controller, isPlaying) {
        while (true) {
            positionMs = controller.currentPosition.coerceAtLeast(0L)
            durationMs = controller.duration.coerceAtLeast(0L)
            shuffleEnabled = controller.shuffleModeEnabled
            repeatMode = controller.repeatMode
            delay(500)
        }
    }

    LaunchedEffect(subTab, currentTrackId) {
        if (subTab == 1 && currentTrackId != null) {
            lyricsText = null
            lyricsText = withContext(Dispatchers.IO) {
                runCatching { api.getLyrics(currentTrackId) }.getOrDefault("")
            }
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = palette.bg,
        dragHandle = { BottomSheetDefaults.DragHandle(color = palette.muted) }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .fillMaxHeight(0.88f)
                .padding(horizontal = 20.dp, vertical = 8.dp),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            // Sélecteur Lecteur / Paroles / File
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.padding(bottom = 16.dp)
            ) {
                listOf("LECTEUR", "PAROLES", "FILE").forEachIndexed { idx, label ->
                    val active = subTab == idx
                    Surface(
                        color = if (active) palette.pillDark else palette.pillLight,
                        shape = RoundedCornerShape(999.dp),
                        modifier = Modifier.clickable { subTab = idx }
                    ) {
                        Text(
                            label,
                            color = if (active) palette.pillDarkFg else palette.fg,
                            style = MaterialTheme.typography.labelMedium,
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 7.dp)
                        )
                    }
                }
            }

            when (subTab) {
                0 -> {
                    Spacer(Modifier.height(8.dp))
                    Surface(
                        color = palette.pillLight,
                        shape = RoundedCornerShape(18.dp),
                        border = BorderStroke(1.dp, palette.border),
                        modifier = Modifier.size(250.dp)
                    ) {
                        if (artUri != null) {
                            AsyncImage(
                                model = artUri,
                                imageLoader = imageLoader,
                                contentDescription = title,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.fillMaxSize()
                            )
                        } else {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(Icons.Default.MusicNote, null, tint = palette.muted, modifier = Modifier.size(64.dp))
                            }
                        }
                    }

                    Spacer(Modifier.height(22.dp))
                    Text(title, style = MaterialTheme.typography.titleMedium, color = palette.fg, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (artist.isNotBlank()) {
                        Spacer(Modifier.height(4.dp))
                        Text(artist, style = MaterialTheme.typography.bodySmall, color = palette.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }

                    Spacer(Modifier.height(18.dp))
                    val sliderMax = durationMs.coerceAtLeast(1L).toFloat()
                    Slider(
                        value = positionMs.toFloat().coerceIn(0f, sliderMax),
                        onValueChange = { positionMs = it.toLong() },
                        onValueChangeFinished = { controller.seekTo(positionMs) },
                        valueRange = 0f..sliderMax,
                        colors = SliderDefaults.colors(
                            thumbColor = palette.accent,
                            activeTrackColor = palette.accent,
                            inactiveTrackColor = palette.pillLight
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text(formatDuration(positionMs), style = MaterialTheme.typography.bodySmall, color = palette.muted)
                        Text(formatDuration(durationMs), style = MaterialTheme.typography.bodySmall, color = palette.muted)
                    }

                    Spacer(Modifier.height(16.dp))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceEvenly,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        IconButton(onClick = {
                            controller.shuffleModeEnabled = !shuffleEnabled
                            shuffleEnabled = controller.shuffleModeEnabled
                        }) {
                            Icon(Icons.Default.Shuffle, "Aléatoire", tint = if (shuffleEnabled) palette.accent else palette.muted)
                        }
                        IconButton(onClick = { controller.seekToPrevious() }) {
                            Icon(Icons.Default.SkipPrevious, "Précédent", tint = palette.fg, modifier = Modifier.size(32.dp))
                        }
                        Surface(
                            color = palette.pillDark,
                            shape = CircleShape,
                            modifier = Modifier
                                .size(62.dp)
                                .clickable { if (controller.isPlaying) controller.pause() else controller.play() }
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    if (isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                                    "Lecture / Pause",
                                    tint = palette.pillDarkFg,
                                    modifier = Modifier.size(34.dp)
                                )
                            }
                        }
                        IconButton(onClick = { controller.seekToNext() }) {
                            Icon(Icons.Default.SkipNext, "Suivant", tint = palette.fg, modifier = Modifier.size(32.dp))
                        }
                        IconButton(onClick = {
                            val next = when (repeatMode) {
                                Player.REPEAT_MODE_OFF -> Player.REPEAT_MODE_ALL
                                Player.REPEAT_MODE_ALL -> Player.REPEAT_MODE_ONE
                                else -> Player.REPEAT_MODE_OFF
                            }
                            controller.repeatMode = next
                            repeatMode = next
                        }) {
                            Icon(
                                if (repeatMode == Player.REPEAT_MODE_ONE) Icons.Default.RepeatOne else Icons.Default.Repeat,
                                "Répéter",
                                tint = if (repeatMode != Player.REPEAT_MODE_OFF) palette.accent else palette.muted
                            )
                        }
                    }

                    Spacer(Modifier.height(14.dp))
                    if (currentTrackId != null) {
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    withContext(Dispatchers.IO) { runCatching { api.toggleFavorite(currentTrackId) } }
                                    favFeedback = !favFeedback
                                }
                            },
                            border = BorderStroke(1.dp, palette.border)
                        ) {
                            Icon(
                                if (favFeedback) Icons.Default.Star else Icons.Default.StarBorder,
                                null,
                                tint = palette.accent,
                                modifier = Modifier.size(18.dp)
                            )
                            Spacer(Modifier.width(8.dp))
                            Text("FAVORI", style = MaterialTheme.typography.labelMedium, color = palette.fg)
                        }
                    }
                }

                1 -> {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f)
                            .verticalScroll(rememberScrollState())
                            .padding(vertical = 8.dp),
                        contentAlignment = Alignment.TopCenter
                    ) {
                        val txt = lyricsText
                        Text(
                            text = when {
                                txt == null -> "Chargement des paroles..."
                                txt.isBlank() -> "Aucune parole disponible pour ce titre."
                                else -> txt
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            color = palette.fg,
                            textAlign = TextAlign.Center
                        )
                    }
                }

                2 -> {
                    val count = controller.mediaItemCount
                    val activeIdx = controller.currentMediaItemIndex
                    LazyColumn(
                        modifier = Modifier.fillMaxWidth().weight(1f),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        items(count) { idx ->
                            val item = controller.getMediaItemAt(idx)
                            val meta = item.mediaMetadata
                            val isCurrent = idx == activeIdx
                            Surface(
                                color = if (isCurrent) palette.pillLight else palette.surface,
                                shape = RoundedCornerShape(10.dp),
                                border = BorderStroke(1.dp, if (isCurrent) palette.accent else palette.border),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        controller.seekToDefaultPosition(idx)
                                        controller.play()
                                    }
                            ) {
                                Column(modifier = Modifier.padding(12.dp)) {
                                    Text(
                                        meta.title?.toString() ?: "Titre",
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = if (isCurrent) FontWeight.Bold else FontWeight.Normal,
                                        color = if (isCurrent) palette.accent else palette.fg,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    val sub = meta.artist?.toString() ?: ""
                                    if (sub.isNotBlank()) {
                                        Text(sub, style = MaterialTheme.typography.bodySmall, color = palette.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
