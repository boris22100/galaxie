package fr.borismallach.galaxie.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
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

private data class Star(
    val x: Float,       // position normalisée [0,1[
    val y: Float,
    val radius: Float,  // en px
    val phase: Float,   // déphasage du scintillement
    val twSpeed: Float, // vitesse de scintillement
    val parallax: Float,// sensibilité au déplacement du globe (profondeur)
    val baseAlpha: Float,
    val accent: Boolean // teinte accent (palette) sinon blanc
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
    var animT by remember { mutableFloatStateOf(0f) }
    val cardSize = 74f

    // Champ d'étoiles déterministe : 3 couches de parallaxe, scintillement lent
    val stars = remember {
        val rnd = kotlin.random.Random(20261226)
        List(110) {
            Star(
                x = rnd.nextFloat(),
                y = rnd.nextFloat(),
                radius = 1f + rnd.nextFloat() * 1.8f,
                phase = rnd.nextFloat() * (2f * PI.toFloat()),
                twSpeed = 0.4f + rnd.nextFloat() * 1.2f,
                parallax = 0.04f + rnd.nextFloat() * 0.12f,
                baseAlpha = 0.25f + rnd.nextFloat() * 0.45f,
                accent = rnd.nextFloat() < 0.22f
            )
        }
    }
    val projectedRef = remember {
        object {
            var value: List<ProjectedAlbum> = emptyList()
        }
    }
    val currentOnAlbumClick by rememberUpdatedState(onAlbumClick)

    // Boucle d'animation : inertie après le geste, puis rotation douce
    // automatique après 1.5s sans interaction.
    LaunchedEffect(Unit) {
        while (true) {
            animT += 0.016f
            if (!dragging) {
                when {
                    abs(flingV) > 0.0004f -> {
                        rotY += flingV
                        flingV *= 0.94f
                    }
                    System.currentTimeMillis() - lastInteractionMs > 1500L ->
                        rotY += 0.004f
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
                        val dt = (main.uptimeMillis - prevT).coerceAtLeast(1L)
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

        // Ambiance spatiale : nébuleuse discrète aux couleurs de la palette
        // + étoiles scintillantes en parallaxe (dessin à la phase draw,
        // animT n'est lu qu'au moment du rendu).
        Canvas(modifier = Modifier.matchParentSize()) {
            val w = size.width
            val h = size.height
            // halo galactique principal (léger, décentré)
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(
                        palette.accent.copy(alpha = 0.15f),
                        Color.Transparent
                    ),
                    center = Offset(w * 0.5f, h * 0.36f),
                    radius = w * 0.85f
                ),
                radius = w * 0.85f,
                center = Offset(w * 0.5f, h * 0.36f)
            )
            // contre-glow secondaire, plus faible
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(
                        palette.pillDark.copy(alpha = if (palette.isDark) 0.20f else 0.10f),
                        Color.Transparent
                    ),
                    center = Offset(w * 0.22f, h * 0.72f),
                    radius = w * 0.55f
                ),
                radius = w * 0.55f,
                center = Offset(w * 0.22f, h * 0.72f)
            )
            stars.forEach { s ->
                val px = (((s.x + rotY * s.parallax) % 1f) + 1f) % 1f * w
                val py = (((s.y + rotX * s.parallax * 0.6f) % 1f) + 1f) % 1f * h
                val tw = 0.55f + 0.45f * sin(animT * s.twSpeed + s.phase)
                val color = if (s.accent) palette.accent else Color.White
                drawCircle(
                    color = color.copy(alpha = (s.baseAlpha * tw).coerceIn(0f, 1f)),
                    radius = s.radius * (0.6f + 0.4f * s.parallax / 0.16f),
                    center = Offset(px, py)
                )
            }
        }

        val projected = basePoints.map { (pt, album) ->
            val (bx, by, bz) = pt
            val x1 = bx * cosY - bz * sinY
            val z1 = bx * sinY + bz * cosY
            val y2 = by * cosX - z1 * sinX
            val z2 = by * sinX + z1 * cosX

            val depth = (z2 + 1.5f) / 2.5f
            val scale = (0.48f + depth * 0.69f) * zoom.coerceIn(0.75f, 1.45f)
            // pochettes lointaines plus estompées : sensation de profondeur cosmique
            val alpha = (0.14f + depth * 0.86f).coerceIn(0.12f, 1f)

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
