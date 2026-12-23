package fr.borismallach.galaxie.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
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
    val cardSize = 74f
    val projectedRef = remember {
        object {
            var value: List<ProjectedAlbum> = emptyList()
        }
    }
    val currentOnAlbumClick by rememberUpdatedState(onAlbumClick)

    // Rotation douce automatique après 1.5s sans interaction
    LaunchedEffect(Unit) {
        while (true) {
            if (System.currentTimeMillis() - lastInteractionMs > 1500L) {
                rotY += 0.004f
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
            .pointerInput(Unit) {
                detectTapGestures { offset ->
                    val tapX = offset.x / density
                    val tapY = offset.y / density
                    val hit = projectedRef.value.asReversed().firstOrNull { item ->
                        val cx = item.xDp + cardSize / 2f
                        val cy = item.yDp + cardSize / 2f
                        val r = (cardSize * item.scale) / 2f
                        val dx = tapX - cx
                        val dy = tapY - cy
                        dx * dx + dy * dy <= r * r
                    }
                    if (hit != null) {
                        currentOnAlbumClick(hit.album)
                    }
                }
            }
            .pointerInput(Unit) {
                detectTransformGestures { _, pan, gestureZoom, _ ->
                    lastInteractionMs = System.currentTimeMillis()
                    rotY -= pan.x * 0.006f
                    rotX = (rotX + pan.y * 0.006f).coerceIn(-1.25f, 1.25f)
                    zoom = (zoom * gestureZoom).coerceIn(0.6f, 2.2f)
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

        Text(
            text = "FAIS TOURNER LE GLOBE · ${albums.size} ALBUMS",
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
