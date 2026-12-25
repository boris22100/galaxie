package fr.borismallach.galaxie.ui

import android.content.Context
import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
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
import androidx.compose.ui.platform.LocalContext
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

private data class GlobePoint(val x: Float, val y: Float, val z: Float, val r: Float)

private data class Star(
    val x: Float,        // position normalisée [0,1[
    val y: Float,
    val radius: Float,   // en px
    val phase: Float,    // déphasage du scintillement
    val twSpeed: Float,  // vitesse de scintillement
    val parallax: Float, // sensibilité au déplacement du globe (profondeur)
    val baseAlpha: Float,
    val accent: Boolean  // teinte accent (palette) sinon blanc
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

    // Style choisi dans Paramètres : "classique" | "spirale" | "spatial" | "organique"
    val style = api.store.globeStyle
    val gyroOn = api.store.globeGyro

    var rotY by remember { mutableFloatStateOf(0f) }
    var rotX by remember { mutableFloatStateOf(0.18f) }
    var zoom by remember { mutableFloatStateOf(1f) }
    var lastInteractionMs by remember { mutableLongStateOf(0L) }
    var dragging by remember { mutableStateOf(false) }
    var flingV by remember { mutableFloatStateOf(0f) }
    var animT by remember { mutableFloatStateOf(0f) }
    val cardSize = 74f
    val projectedRef = remember {
        object {
            var value: List<ProjectedAlbum> = emptyList()
        }
    }
    val currentOnAlbumClick by rememberUpdatedState(onAlbumClick)

    // Parallaxe gyroscopique (optionnelle) : inclinaison du téléphone →
    // léger balayage du globe, filtré en passe basse pour rester subtil.
    val gyroX = remember { mutableFloatStateOf(0f) }
    val gyroY = remember { mutableFloatStateOf(0f) }
    val context = LocalContext.current
    DisposableEffect(gyroOn) {
        if (!gyroOn) {
            gyroX.floatValue = 0f
            gyroY.floatValue = 0f
            onDispose { }
        } else {
            val sm = context.getSystemService(Context.SENSOR_SERVICE) as SensorManager
            val sensor = sm.getDefaultSensor(Sensor.TYPE_ACCELEROMETER)
            var fx = 0f
            var fy = 0f
            val listener = object : SensorEventListener {
                override fun onSensorChanged(event: SensorEvent) {
                    val tx = (event.values[0] / SensorManager.GRAVITY_EARTH).coerceIn(-1f, 1f)
                    val ty = (event.values[1] / SensorManager.GRAVITY_EARTH).coerceIn(-1f, 1f)
                    fx += (tx - fx) * 0.08f
                    fy += (ty - fy) * 0.08f
                    gyroY.floatValue = fx * 0.07f
                    gyroX.floatValue = -fy * 0.07f
                }

                override fun onAccuracyChanged(sensor: Sensor?, accuracy: Int) {}
            }
            if (sensor != null) sm.registerListener(listener, sensor, SensorManager.SENSOR_DELAY_GAME)
            onDispose { sm.unregisterListener(listener) }
        }
    }

    // Boucle d'animation : inertie après le geste, puis rotation automatique
    // (constante, respiration en organique, très lente en spirale où la
    // rotation différentielle prend le relais).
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
                        rotY += when (style) {
                            "organique" -> 0.004f * (0.55f + 0.45f * sin(animT * 0.35f))
                            "spirale" -> 0.0018f
                            else -> 0.004f
                        }
                    else -> flingV = 0f
                }
            }
            delay(16L)
        }
    }

    val displayed = remember(albums) { albums.take(60) }
    val basePoints = remember(displayed, style) {
        val n = displayed.size.coerceAtLeast(1)
        if (style == "spirale") {
            // Galaxie : 3 bras spiraux, bulbe central plus dense, disque fin
            val arms = 3
            displayed.mapIndexed { i, album ->
                val t = i.toFloat() / n
                val angle = (i % arms) * (2f * PI.toFloat() / arms) + t * 3.2f * PI.toFloat()
                val r = 0.14f + 0.86f * sqrt(t)
                val rnd = sin(i * 12.9898f) * 43758.5453f
                val frac = rnd - floor(rnd)
                val y = (frac - 0.5f) * 0.30f * (1.1f - r)
                GlobePoint(cos(angle) * r, y, sin(angle) * r, r) to album
            }
        } else {
            // Sphère (distribution spirale dorée)
            val goldenAngle = (PI * (3.0 - sqrt(5.0))).toFloat()
            displayed.mapIndexed { i, album ->
                val y = 1f - ((i + 0.5f) / n) * 2f
                val r = sqrt((1f - y * y).coerceAtLeast(0f))
                val theta = goldenAngle * i
                val x = cos(theta) * r
                val z = sin(theta) * r
                GlobePoint(x, y, z, sqrt(x * x + z * z)) to album
            }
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

        val effRotY = rotY + gyroY.floatValue
        val effRotX = (rotX + gyroX.floatValue).coerceIn(-1.25f, 1.25f)
        val cosX = cos(effRotX)
        val sinX = sin(effRotX)

        // Ambiance spatiale (styles "spatial" et "spirale") : nébuleuse
        // discrète + étoiles scintillantes en parallaxe, dessinées en phase
        // draw (animT lu hors recomposition).
        if (style == "spatial" || style == "spirale") {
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
        }

        val projected = basePoints.mapIndexed { idx, (pt, album) ->
            val (bx, by, bz, pr) = pt
            // Rotation différentielle (spirale) : le centre tourne plus vite
            // que les bords, comme une vraie galaxie.
            val rotYp = if (style == "spirale") effRotY + animT * 0.06f * (1.35f - pr) else effRotY
            val cosY = cos(rotYp)
            val sinY = sin(rotYp)
            val x1 = bx * cosY - bz * sinY
            val z1 = bx * sinY + bz * cosY
            val y2 = by * cosX - z1 * sinX
            val z2 = by * sinX + z1 * cosX

            val depth = (z2 + 1.5f) / 2.5f
            val zoomC = zoom.coerceIn(0.75f, 1.45f)
            val scale = if (style == "classique") (0.52f + depth * 0.65f) * zoomC
                        else (0.48f + depth * 0.69f) * zoomC
            // pochettes lointaines plus estompées (sauf classique, rendu d'origine)
            val alpha = if (style == "classique") (0.28f + depth * 0.72f).coerceIn(0.25f, 1f)
                        else (0.14f + depth * 0.86f).coerceIn(0.12f, 1f)

            // flottement apesanteur (organique) : micro-orbites par pochette
            val floatX = if (style == "organique") sin(animT * 0.7f + idx * 1.7f) * 3f else 0f
            val floatY = if (style == "organique") cos(animT * 0.55f + idx * 2.3f) * 3f else 0f

            ProjectedAlbum(
                album = album,
                xDp = centerX + x1 * radius - (cardSize / 2f) + floatX,
                yDp = centerY + y2 * radius - (cardSize / 2f) + floatY,
                z = z2,
                scale = scale,
                alpha = alpha
            )
        }.sortedBy { it.z }

        projectedRef.value = projected

        projected.forEach { item ->
            // halo au premier plan (organique)
            if (style == "organique" && item.z > 0.82f) {
                val glow = ((item.z - 0.82f) / 0.18f).coerceIn(0f, 1f)
                Surface(
                    color = Color.Transparent,
                    shape = CircleShape,
                    modifier = Modifier
                        .offset(
                            x = (item.xDp - cardSize * 0.175f).dp,
                            y = (item.yDp - cardSize * 0.175f).dp
                        )
                        .size((cardSize * 1.35f).dp)
                        .zIndex(item.z + 1.9f)
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(
                                Brush.radialGradient(
                                    listOf(
                                        palette.accent.copy(alpha = 0.22f * glow),
                                        Color.Transparent
                                    )
                                )
                            )
                    )
                }
            }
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

private val stars: List<Star> = run {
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
