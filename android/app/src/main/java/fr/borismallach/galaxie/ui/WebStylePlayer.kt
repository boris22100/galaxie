package fr.borismallach.galaxie.ui

import android.net.Uri
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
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
fun WebStylePlayerBar(
    api: GalaxieApi,
    controller: MediaController?,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    isPlaying: Boolean,
    title: String,
    artist: String,
    specs: String,
    artUri: Uri?
) {
    val scope = rememberCoroutineScope()
    var expanded by remember { mutableStateOf(false) }
    var showQueueSheet by remember { mutableStateOf(false) }
    var showShareSheet by remember { mutableStateOf(false) }

    var positionMs by remember { mutableLongStateOf(0L) }
    var durationMs by remember { mutableLongStateOf(0L) }
    var shuffleEnabled by remember { mutableStateOf(false) }
    var repeatMode by remember { mutableIntStateOf(Player.REPEAT_MODE_OFF) }
    var favFeedback by remember { mutableStateOf(false) }

    val currentTrackId = controller?.currentMediaItem?.mediaId?.removePrefix("track:")?.toLongOrNull()

    LaunchedEffect(controller, expanded, isPlaying) {
        while (true) {
            if (controller != null) {
                positionMs = controller.currentPosition.coerceAtLeast(0L)
                durationMs = controller.duration.coerceAtLeast(0L)
                shuffleEnabled = controller.shuffleModeEnabled
                repeatMode = controller.repeatMode
            }
            delay(500L)
        }
    }

    val spinTransition = rememberInfiniteTransition(label = "cdSpin")
    val spinAngle by spinTransition.animateFloat(
        initialValue = 0f,
        targetValue = 360f,
        animationSpec = infiniteRepeatable(tween(8000, easing = LinearEasing), RepeatMode.Restart),
        label = "cdAngle"
    )

    AnimatedContent(
        targetState = expanded,
        modifier = Modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .padding(horizontal = 12.dp, vertical = 10.dp),
        label = "playerExpand"
    ) { isExpanded ->
        if (!isExpanded) {
            // Mode réduit : pilule façon Web (pochette + titre/artiste + Play/Pause + Suivant + ^)
            Surface(
                color = palette.surface,
                shape = RoundedCornerShape(999.dp),
                border = BorderStroke(1.dp, palette.border),
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { expanded = true }
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    SpinningDisc(artUri, imageLoader, palette, isPlaying, spinAngle, 42)
                    Spacer(Modifier.width(12.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            title,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Bold,
                            color = palette.fg
                        )
                        if (artist.isNotBlank()) {
                            Text(
                                if (specs.isNotBlank()) "$artist · $specs" else artist,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                style = MaterialTheme.typography.bodySmall,
                                color = palette.muted
                            )
                        }
                    }
                    Surface(
                        color = palette.pillDark,
                        shape = CircleShape,
                        modifier = Modifier
                            .size(40.dp)
                            .clickable { if (controller?.isPlaying == true) controller.pause() else controller?.play() }
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(
                                if (isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                                "Lecture / Pause",
                                tint = palette.pillDarkFg
                            )
                        }
                    }
                    IconButton(onClick = { controller?.seekToNext() }) {
                        Icon(Icons.Default.SkipNext, "Suivant", tint = palette.fg)
                    }
                    IconButton(onClick = { expanded = true }) {
                        Icon(Icons.Default.KeyboardArrowUp, "Déplier", tint = palette.fg)
                    }
                }
            }
        } else {
            // Mode déplié : carte arrondie identique à la version Web (sans paroles)
            Surface(
                color = palette.surface,
                shape = RoundedCornerShape(22.dp),
                border = BorderStroke(1.dp, palette.border),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(modifier = Modifier.clickable { showShareSheet = true }) { SpinningDisc(artUri, imageLoader, palette, isPlaying, spinAngle, 52) }
                        Spacer(Modifier.width(14.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                title,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                style = MaterialTheme.typography.titleMedium,
                                color = palette.fg
                            )
                            if (artist.isNotBlank()) {
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    artist,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = palette.muted
                                )
                            }
                            if (specs.isNotBlank()) {
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    specs,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = palette.muted
                                )
                            }
                        }
                    }

                    Spacer(Modifier.height(6.dp))
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                        val remaining = (durationMs - positionMs).coerceAtLeast(0L)
                        Text(
                            "${formatDuration(positionMs)} / -${formatDuration(remaining)}",
                            style = MaterialTheme.typography.bodySmall,
                            color = palette.muted
                        )
                    }

                    val sliderMax = durationMs.coerceAtLeast(1L).toFloat()
                    Slider(
                        value = positionMs.toFloat().coerceIn(0f, sliderMax),
                        onValueChange = { positionMs = it.toLong() },
                        onValueChangeFinished = { controller?.seekTo(positionMs) },
                        valueRange = 0f..sliderMax,
                        colors = SliderDefaults.colors(
                            thumbColor = palette.pillDark,
                            activeTrackColor = palette.pillDark,
                            inactiveTrackColor = palette.pillLight
                        ),
                        modifier = Modifier.fillMaxWidth().height(28.dp)
                    )

                    HorizontalDivider(color = palette.border, thickness = 1.dp, modifier = Modifier.padding(vertical = 8.dp))

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        IconButton(onClick = { controller?.seekToPrevious() }, modifier = Modifier.size(38.dp)) {
                            Icon(Icons.Default.SkipPrevious, "Précédent", tint = palette.fg)
                        }
                        Surface(
                            color = palette.pillDark,
                            shape = CircleShape,
                            modifier = Modifier
                                .size(48.dp)
                                .clickable { if (controller?.isPlaying == true) controller.pause() else controller?.play() }
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    if (isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                                    "Lecture / Pause",
                                    tint = palette.pillDarkFg,
                                    modifier = Modifier.size(26.dp)
                                )
                            }
                        }
                        IconButton(onClick = { controller?.seekToNext() }, modifier = Modifier.size(38.dp)) {
                            Icon(Icons.Default.SkipNext, "Suivant", tint = palette.fg)
                        }
                        IconButton(
                            onClick = {
                                if (currentTrackId != null) {
                                    scope.launch {
                                        withContext(Dispatchers.IO) { runCatching { api.toggleFavorite(currentTrackId) } }
                                        favFeedback = !favFeedback
                                    }
                                }
                            },
                            modifier = Modifier.size(38.dp)
                        ) {
                            Icon(
                                if (favFeedback) Icons.Default.Star else Icons.Default.StarBorder,
                                "Favori",
                                tint = if (favFeedback) palette.accent else palette.fg
                            )
                        }
                        IconButton(
                            onClick = {
                                controller?.let {
                                    it.shuffleModeEnabled = !shuffleEnabled
                                    shuffleEnabled = it.shuffleModeEnabled
                                }
                            },
                            modifier = Modifier.size(38.dp)
                        ) {
                            Icon(Icons.Default.Shuffle, "Aléatoire", tint = if (shuffleEnabled) palette.accent else palette.muted)
                        }
                        IconButton(
                            onClick = {
                                controller?.let {
                                    val next = when (repeatMode) {
                                        Player.REPEAT_MODE_OFF -> Player.REPEAT_MODE_ALL
                                        Player.REPEAT_MODE_ALL -> Player.REPEAT_MODE_ONE
                                        else -> Player.REPEAT_MODE_OFF
                                    }
                                    it.repeatMode = next
                                    repeatMode = next
                                }
                            },
                            modifier = Modifier.size(38.dp)
                        ) {
                            Icon(
                                if (repeatMode == Player.REPEAT_MODE_ONE) Icons.Default.RepeatOne else Icons.Default.Repeat,
                                "Répéter",
                                tint = if (repeatMode != Player.REPEAT_MODE_OFF) palette.accent else palette.muted
                            )
                        }
                        IconButton(onClick = { showQueueSheet = true }, modifier = Modifier.size(38.dp)) {
                            Icon(Icons.Default.QueueMusic, "File d'attente", tint = palette.fg)
                        }
                        IconButton(onClick = { expanded = false }, modifier = Modifier.size(38.dp)) {
                            Icon(Icons.Default.KeyboardArrowDown, "Replier", tint = palette.fg)
                        }
                    }
                }
            }
        }
    }


    if (showShareSheet) {
        ShareStorySheet(
            title = title,
            artist = artist,
            artUri = artUri,
            imageLoader = imageLoader,
            palette = palette,
            onDismiss = { showShareSheet = false }
        )
    }

    if (showQueueSheet && controller != null) {
        ModalBottomSheet(
            onDismissRequest = { showQueueSheet = false },
            containerColor = palette.bg,
            dragHandle = { BottomSheetDefaults.DragHandle(color = palette.muted) }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight(0.65f)
                    .padding(horizontal = 16.dp, vertical = 8.dp)
            ) {
                Text("FILE D'ATTENTE", style = MaterialTheme.typography.titleMedium, color = palette.fg)
                Spacer(Modifier.height(12.dp))
                val count = controller.mediaItemCount
                val activeIdx = controller.currentMediaItemIndex
                LazyColumn(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    items(count) { idx ->
                        val meta = controller.getMediaItemAt(idx).mediaMetadata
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

@Composable
private fun SpinningDisc(
    artUri: Uri?,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    isPlaying: Boolean,
    spinAngle: Float,
    sizeDp: Int
) {
    Box(
        modifier = Modifier
            .size(sizeDp.dp)
            .clip(CircleShape)
            .background(palette.pillLight)
            .border(1.5.dp, palette.border, CircleShape)
            .rotate(if (isPlaying) spinAngle else 0f),
        contentAlignment = Alignment.Center
    ) {
        if (artUri != null) {
            AsyncImage(
                model = artUri,
                imageLoader = imageLoader,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize()
            )
        } else {
            Icon(Icons.Default.MusicNote, null, tint = palette.muted, modifier = Modifier.size(20.dp))
        }
        Box(
            modifier = Modifier
                .size(10.dp)
                .clip(CircleShape)
                .background(palette.bg)
                .border(1.dp, palette.border, CircleShape)
        )
    }
}
