package fr.borismallach.galaxie.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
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
    var isDragging by remember { mutableStateOf(false) }

    // Rotation douce automatique quand l'utilisateur ne touche pas l'écran
    LaunchedEffect(isDragging) {
        while (!isDragging) {
            rotY += 0.0045f
            delay(16L)
        }
    }

    // Limiter à 60 pochettes max sur la sphère pour garder un 60fps fluide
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
                detectDragGestures(
                    onDragStart = { isDragging = true },
                    onDragEnd = { isDragging = false },
                    onDragCancel = { isDragging = false },
                    onDrag = { change, dragAmount ->
                        change.consume()
                        rotY += dragAmount.x * 0.006f
                        rotX = (rotX - dragAmount.y * 0.006f).coerceIn(-1.2f, 1.2f)
                    }
                )
            }
    ) {
        val centerX = maxWidth.value / 2f
        val centerY = maxHeight.value / 2f
        val radius = minOf(maxWidth.value, maxHeight.value) * 0.37f
        val cardSize = 74f

        val cosY = cos(rotY)
        val sinY = sin(rotY)
        val cosX = cos(rotX)
        val sinX = sin(rotX)

        val projected = basePoints.map { (pt, album) ->
            val (bx, by, bz) = pt
            // Rotation autour de Y puis X
            val x1 = bx * cosY - bz * sinY
            val z1 = bx * sinY + bz * cosY
            val y2 = by * cosX - z1 * sinX
            val z2 = by * sinX + z1 * cosX

            val depth = (z2 + 1.5f) / 2.5f // ~0.2 à 1.0
            val scale = 0.52f + depth * 0.65f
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

        projected.forEach { item ->
            Surface(
                color = palette.pillLight,
                shape = CircleShape,
                border = BorderStroke(1.2.dp, if (item.z > 0.35f) palette.accent else palette.border),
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
                    .clickable { onAlbumClick(item.album) }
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

        // Légende discrète en bas du globe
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
