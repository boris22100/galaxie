package fr.borismallach.galaxie.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import coil.ImageLoader
import coil.compose.AsyncImage
import fr.borismallach.galaxie.data.AlbumDto
import fr.borismallach.galaxie.data.GalaxieApi
import kotlinx.coroutines.delay
import kotlin.math.*

private data class ProjectedAlbum(
    val album: AlbumDto,
    val xDp: Float,
    val yDp: Float,
    val z: Float,
    val scale: Float,
    val alpha: Float
)

@Composable
fun GlobeView(
    albums: List<AlbumDto>,
    api: GalaxieApi,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    onAlbumClick: (AlbumDto) -> Unit
) {
    if (albums.isEmpty()) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Text("Chargement du globe...", style = MaterialTheme.typography.bodySmall, color = palette.muted)
        }
        return
    }

    var rotY by remember { mutableFloatStateOf(0f) }
    var rotX by remember { mutableFloatStateOf(0.18f) }
    var zoom by remember { mutableFloatStateOf(1f) }
    var lastInteractionMs by remember { mutableLongStateOf(0L) }
    var dragging by remember { mutableStateOf(false) }
    var flingV by remember { mutableFloatStateOf(0f) }
    var autoRotate by remember { mutableStateOf(api.store.globeAutoRotate) }
    var speed by remember { mutableFloatStateOf(api.store.globeRotSpeed) }
    val cardSize = 74f
    val projectedRef = remember {
        object {
            var value: List<ProjectedAlbum> = emptyList()
        }
    }
    val currentOnAlbumClick by rememberUpdatedState(onAlbumClick)

    // Boucle d'animation : inertie après le geste, puis rotation automatique
    // réglable (pause possible, vitesse persistée dans SessionStore).
    LaunchedEffect(Unit) {
        while (true) {
            if (!dragging) {
                when {
                    abs(flingV) > 0.0004f -> {
                        rotY += flingV
                        flingV *= 0.94f
                    }
                    autoRotate && speed > 0f &&
                        System.currentTimeMillis() - lastInteractionMs > 1500L ->
                        rotY += 0.004f * speed
                    else -> flingV = 0f
                }
            }
            delay(16L)
        }
    }

    val displayed = remember(albums) { albums.take(60) }
    val basePoints = remember(displayed) {
        val n = displayed.size.coerceAtLeast(1)
        val goldenAngle = (PI * (3.0 - sqrt(5.0))).toFloat()
        displayed.mapIndexed { i, album ->
            val y = 1f - ((i + 0.5f) / n) * 2f
            val r = sqrt((1f - y * y).coerceAtLeast(0f))
            val theta = goldenAngle * i
            Triple(cos(theta) * r, y, sin(theta) * r) to album
        }
    }

    BoxWithConstraints(
        modifier = Modifier
            .fillMaxSize()
            // Geste unifié : tap = ouverture d'album, 1 doigt = rotation (le
            // contenu suit le doigt, avec inertie au relâchement), 2 doigts =
            // pinch-zoom. Un seul pointerInput évite tout conflit de
            // consommation d'événements entre détecteurs.
            .pointerInput(Unit) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    dragging = true
                    flingV = 0f
                    lastInteractionMs = System.currentTimeMillis()
                    var prevX = down.position.x
                    var prevY = down.position.y
                    var prevT = down.uptimeMillis
                    var velocity = 0f
                    var maxPointers = 1
                    var totalMove = 0f
                    var lastX = down.position.x
                    var lastY = down.position.y
                    while (true) {
                        val event = awaitPointerEvent()
                        val pressed = event.changes.filter { it.pressed }
                        if (pressed.isEmpty()) break
                        maxPointers = maxOf(maxPointers, pressed.size)
                        zoom = (zoom * event.calculateZoom()).coerceIn(0.6f, 2.2f)
                        val main = pressed.first()
                        val dx = main.position.x - prevX
                        val dy = main.position.y - prevY
                        val dt = (main.uptimeMillis - prevT).coerceAtLeast(1f)
                        rotY -= dx * 0.005f
                        rotX = (rotX + dy * 0.005f).coerceIn(-1.25f, 1.25f)
                        // vitesse de rotation (rad/frame) lissée sur le dernier mouvement
                        velocity = velocity * 0.6f + (-dx / dt) * 16f * 0.005f * 0.4f
                        totalMove += abs(dx) + abs(dy)
                        prevX = main.position.x
                        prevY = main.position.y
                        prevT = main.uptimeMillis
                        lastX = main.position.x
                        lastY = main.position.y
                        lastInteractionMs = System.currentTimeMillis()
                        event.changes.forEach { if (it.pressed) it.consume() }
                    }
                    dragging = false
                    flingV = velocity.coerceIn(-0.06f, 0.06f)
                    // Tap (1 doigt, quasi immobile) : ouverture de l'album visé
                    if (maxPointers == 1 && totalMove < viewConfiguration.touchSlop) {
                        val tapX = lastX / density
                        val tapY = lastY / density
                        val hit = projectedRef.value.asReversed().firstOrNull { item ->
                            val cx = item.xDp + cardSize / 2f
                            val cy = item.yDp + cardSize / 2f
                            val r = (cardSize * item.scale) / 2f
                            val tdx = tapX - cx
                            val tdy = tapY - cy
                            tdx * tdx + tdy * tdy <= r * r
                        }
                        if (hit != null) currentOnAlbumClick(hit.album)
                    }
                }
            }
    ) {
        val centerX = maxWidth.value / 2f
        val centerY = maxHeight.value / 2f
        val radius = minOf(maxWidth.value, maxHeight.value) * 0.37f * zoom

        val cosY = cos(rotY)
        val sinY = sin(rotY)
        val cosX = cos(rotX)
        val sinX = sin(rotX)

        val projected = basePoints.map { (pt, album) ->
            val (bx, by, bz) = pt
            val x1 = bx * cosY - bz * sinY
            val z1 = bx * sinY + bz * cosY
            val y2 = by * cosX - z1 * sinX
            val z2 = by * sinX + z1 * cosX

            val depth = (z2 + 1.5f) / 2.5f
            val scale = (0.52f + depth * 0.65f) * zoom.coerceIn(0.75f, 1.45f)
            val alpha = (0.28f + depth * 0.72f).coerceIn(0.25f, 1f)

            ProjectedAlbum(
                album = album,
                xDp = centerX + x1 * radius - (cardSize / 2f),
                yDp = centerY + y2 * radius - (cardSize / 2f),
                z = z2,
                scale = scale,
                alpha = alpha
            )
        }.sortedBy { it.z }

        projectedRef.value = projected

        projected.forEach { item ->
            Surface(
                color = palette.pillLight,
                shape = CircleShape,
                modifier = Modifier
                    .offset(x = item.xDp.dp, y = item.yDp.dp)
                    .size(cardSize.dp)
                    .zIndex(item.z + 2f)
                    .graphicsLayer {
                        scaleX = item.scale
                        scaleY = item.scale
                        alpha = item.alpha
                    }
                    .clip(CircleShape)
            ) {
                AsyncImage(
                    model = api.coverUrl(item.album.coverHash),
                    imageLoader = imageLoader,
                    contentDescription = item.album.title,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize().background(palette.pillLight)
                )
            }
        }

        // Contrôles de rotation : pause/reprise + vitesse (persistés)
        Row(
            modifier = Modifier
                .align(Alignment.TopEnd)
                .padding(top = 8.dp, end = 8.dp)
                .clip(RoundedCornerShape(20.dp))
                .background(palette.pillDark.copy(alpha = 0.85f))
                .padding(start = 4.dp, end = 10.dp, top = 2.dp, bottom = 2.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            IconButton(
                onClick = {
                    autoRotate = !autoRotate
                    api.store.globeAutoRotate = autoRotate
                    if (autoRotate) lastInteractionMs = 0L
                },
                modifier = Modifier.size(34.dp)
            ) {
                Icon(
                    imageVector = if (autoRotate) Icons.Default.Pause else Icons.Default.PlayArrow,
                    contentDescription = if (autoRotate) "Arrêter la rotation" else "Relancer la rotation",
                    tint = palette.fg,
                    modifier = Modifier.size(20.dp)
                )
            }
            Text(
                text = "%.1fx".format(speed),
                style = MaterialTheme.typography.labelSmall,
                color = palette.fg
            )
            Slider(
                value = speed,
                onValueChange = { speed = it },
                onValueChangeFinished = { api.store.globeRotSpeed = speed },
                valueRange = 0.25f..3f,
                modifier = Modifier
                    .width(110.dp)
                    .height(26.dp)
            )
        }

        Text(
            text = if (autoRotate && speed > 0f) {
                "FAIS TOURNER LE GLOBE · ${albums.size} ALBUMS"
            } else {
                "ROTATION EN PAUSE · ${albums.size} ALBUMS"
            },
            style = MaterialTheme.typography.bodySmall,
            color = palette.muted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .padding(bottom = 12.dp)
        )
    }
}
