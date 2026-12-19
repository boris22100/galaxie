package fr.borismallach.galaxie

import android.Manifest
import android.content.ComponentName
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import coil.ImageLoader
import coil.compose.AsyncImage
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.MoreExecutors
import fr.borismallach.galaxie.data.*
import fr.borismallach.galaxie.media.GalaxieMediaService
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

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

private val Palettes = mapOf(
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

private val MonoTypography = Typography(
    headlineMedium = TextStyle(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 22.sp, letterSpacing = 2.sp),
    titleMedium = TextStyle(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 15.sp, letterSpacing = 1.sp),
    bodyMedium = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 13.sp),
    bodySmall = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 11.sp),
    labelMedium = TextStyle(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 11.sp, letterSpacing = 0.8.sp)
)

class MainActivity : ComponentActivity() {

    private var controllerFuture: ListenableFuture<MediaController>? = null
    private var mediaControllerState = mutableStateOf<MediaController?>(null)

    private val notifPermLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        if (Build.VERSION.SDK_INT >= 33 &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            notifPermLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }

        val api = GalaxieApi(this)
        setContent {
            var themeId by remember { mutableStateOf(api.store.theme) }
            val palette = Palettes[themeId] ?: Palettes.getValue("bowiz")
            val scheme = if (palette.isDark) {
                darkColorScheme(
                    primary = palette.pillDark,
                    onPrimary = palette.pillDarkFg,
                    background = palette.bg,
                    onBackground = palette.fg,
                    surface = palette.surface,
                    onSurface = palette.fg,
                    outline = palette.border
                )
            } else {
                lightColorScheme(
                    primary = palette.pillDark,
                    onPrimary = palette.pillDarkFg,
                    background = palette.bg,
                    onBackground = palette.fg,
                    surface = palette.surface,
                    onSurface = palette.fg,
                    outline = palette.border
                )
            }

            MaterialTheme(colorScheme = scheme, typography = MonoTypography) {
                GalaxieApp(
                    api = api,
                    controller = mediaControllerState.value,
                    palette = palette,
                    onSelectTheme = { next ->
                        themeId = next
                        api.store.theme = next
                    }
                )
            }
        }
    }

    override fun onStart() {
        super.onStart()
        val token = SessionToken(this, ComponentName(this, GalaxieMediaService::class.java))
        controllerFuture = MediaController.Builder(this, token).buildAsync()
        controllerFuture?.addListener({
            mediaControllerState.value = runCatching { controllerFuture?.get() }.getOrNull()
        }, MoreExecutors.directExecutor())
    }

    override fun onStop() {
        controllerFuture?.let { MediaController.releaseFuture(it) }
        controllerFuture = null
        mediaControllerState.value = null
        super.onStop()
    }
}

@Composable
fun GalaxieApp(
    api: GalaxieApi,
    controller: MediaController?,
    palette: GalaxiePalette,
    onSelectTheme: (String) -> Unit
) {
    var loggedIn by remember { mutableStateOf(api.store.isLoggedIn()) }

    if (!loggedIn) {
        LoginScreen(api = api, palette = palette, onLoggedIn = { loggedIn = true })
    } else {
        LibraryScreen(
            api = api,
            controller = controller,
            palette = palette,
            onSelectTheme = onSelectTheme,
            onLogout = {
                api.store.clear()
                controller?.stop()
                loggedIn = false
            }
        )
    }
}

@Composable
fun LoginScreen(api: GalaxieApi, palette: GalaxiePalette, onLoggedIn: () -> Unit) {
    val scope = rememberCoroutineScope()
    // Ne pas préremplir l'URL du serveur par défaut
    var url by remember { mutableStateOf(api.store.serverUrl) }
    var user by remember { mutableStateOf(api.store.username) }
    var pass by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(palette.bg)
            .padding(20.dp),
        contentAlignment = Alignment.Center
    ) {
        Surface(
            color = palette.surface,
            shape = RoundedCornerShape(18.dp),
            border = BorderStroke(1.dp, palette.border),
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(
                modifier = Modifier.padding(24.dp),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                Image(
                    painter = painterResource(id = R.drawable.ic_galaxie_logo),
                    contentDescription = "Galaxie",
                    modifier = Modifier.size(56.dp).clip(CircleShape)
                )
                Spacer(Modifier.height(10.dp))
                Text("GALAXIE", style = MaterialTheme.typography.headlineMedium, color = palette.fg)
                Text("TON UNIVERS MUSICAL", style = MaterialTheme.typography.bodySmall, color = palette.muted)
                Spacer(Modifier.height(20.dp))

                OutlinedTextField(
                    value = url,
                    onValueChange = { url = it },
                    label = { Text("URL du serveur") },
                    placeholder = { Text("https://musique.exemple.fr") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                Spacer(Modifier.height(10.dp))
                OutlinedTextField(
                    value = user,
                    onValueChange = { user = it },
                    label = { Text("Utilisateur") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                Spacer(Modifier.height(10.dp))
                OutlinedTextField(
                    value = pass,
                    onValueChange = { pass = it },
                    label = { Text("Mot de passe") },
                    singleLine = true,
                    visualTransformation = PasswordVisualTransformation(),
                    modifier = Modifier.fillMaxWidth()
                )
                error?.let {
                    Spacer(Modifier.height(10.dp))
                    Text(it, color = Color(0xFFF87171), style = MaterialTheme.typography.bodySmall)
                }
                Spacer(Modifier.height(18.dp))
                Button(
                    onClick = {
                        if (url.isBlank()) {
                            error = "Saisis l'URL de ton serveur Galaxie"
                            return@Button
                        }
                        loading = true
                        error = null
                        scope.launch {
                            val res = withContext(Dispatchers.IO) { api.login(url, user, pass) }
                            loading = false
                            res.onSuccess { onLoggedIn() }
                                .onFailure { error = it.message ?: "Erreur de connexion" }
                        }
                    },
                    enabled = !loading,
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = palette.pillDark, contentColor = palette.pillDarkFg),
                    modifier = Modifier.fillMaxWidth().height(48.dp)
                ) {
                    Text(if (loading) "CONNEXION..." else "SE CONNECTER", style = MaterialTheme.typography.labelMedium)
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryScreen(
    api: GalaxieApi,
    controller: MediaController?,
    palette: GalaxiePalette,
    onSelectTheme: (String) -> Unit,
    onLogout: () -> Unit
) {
    val context = LocalContext.current
    val imageLoader = remember(api) {
        ImageLoader.Builder(context)
            .okHttpClient(api.httpClient)
            .build()
    }

    val scope = rememberCoroutineScope()
    var tab by remember { mutableIntStateOf(0) }
    var albums by remember { mutableStateOf<List<AlbumDto>>(emptyList()) }
    var tracks by remember { mutableStateOf<List<TrackDto>>(emptyList()) }
    var playlists by remember { mutableStateOf<List<PlaylistDto>>(emptyList()) }
    var selectedTitle by remember { mutableStateOf<String?>(null) }
    var showThemeDialog by remember { mutableStateOf(false) }

    var isPlaying by remember { mutableStateOf(false) }
    var currentTitle by remember { mutableStateOf("Aucune lecture") }
    var currentArtist by remember { mutableStateOf("") }
    var currentArtUri by remember { mutableStateOf<Uri?>(null) }

    DisposableEffect(controller) {
        val listener = object : Player.Listener {
            override fun onIsPlayingChanged(playing: Boolean) { isPlaying = playing }
            override fun onMediaMetadataChanged(meta: MediaMetadata) {
                currentTitle = meta.title?.toString() ?: "Galaxie"
                currentArtist = meta.artist?.toString() ?: ""
                currentArtUri = meta.artworkUri
            }
        }
        controller?.let {
            isPlaying = it.isPlaying
            currentTitle = it.mediaMetadata.title?.toString() ?: "Aucune lecture"
            currentArtist = it.mediaMetadata.artist?.toString() ?: ""
            currentArtUri = it.mediaMetadata.artworkUri
            it.addListener(listener)
        }
        onDispose { controller?.removeListener(listener) }
    }

    LaunchedEffect(tab) {
        selectedTitle = null
        withContext(Dispatchers.IO) {
            runCatching {
                when (tab) {
                    0 -> albums = api.getAlbums()
                    1 -> tracks = api.getFavorites()
                    2 -> tracks = api.getRecent()
                    3 -> playlists = api.getPlaylists()
                }
            }
        }
    }

    fun playList(list: List<TrackDto>, startIndex: Int) {
        val ctrl = controller ?: return
        val items = list.map { t ->
            MediaItem.Builder()
                .setMediaId("track:${t.id}")
                .setUri(api.streamUrl(t.id))
                .setMediaMetadata(
                    MediaMetadata.Builder()
                        .setTitle(t.title)
                        .setArtist(t.artist)
                        .setAlbumTitle(t.album)
                        .setArtworkUri(api.coverUrl(t.coverHash)?.let(Uri::parse))
                        .build()
                )
                .build()
        }
        ctrl.setMediaItems(items, startIndex, 0L)
        ctrl.prepare()
        ctrl.play()
    }

    val spinTransition = rememberInfiniteTransition(label = "cdSpin")
    val spinAngle by spinTransition.animateFloat(
        initialValue = 0f,
        targetValue = 360f,
        animationSpec = infiniteRepeatable(tween(8000, easing = LinearEasing), RepeatMode.Restart),
        label = "cdAngle"
    )

    Scaffold(
        containerColor = palette.bg,
        topBar = {
            TopAppBar(
                title = {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        if (selectedTitle == null) {
                            Image(
                                painter = painterResource(id = R.drawable.ic_galaxie_logo),
                                contentDescription = null,
                                modifier = Modifier.size(26.dp).clip(CircleShape)
                            )
                        }
                        Text(
                            (selectedTitle ?: "GALAXIE").uppercase(),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.titleMedium,
                            color = palette.fg
                        )
                    }
                },
                navigationIcon = {
                    if (selectedTitle != null) {
                        IconButton(onClick = { selectedTitle = null }) {
                            Icon(Icons.Default.ArrowBack, contentDescription = "Retour", tint = palette.fg)
                        }
                    }
                },
                actions = {
                    IconButton(onClick = { showThemeDialog = true }) {
                        Icon(Icons.Default.Palette, contentDescription = "Thème", tint = palette.fg)
                    }
                    IconButton(onClick = onLogout) {
                        Icon(Icons.Default.Logout, contentDescription = "Déconnexion", tint = palette.fg)
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = palette.surface)
            )
        },
        bottomBar = {
            Column(modifier = Modifier.background(palette.bg)) {
                // Barre de lecture en pilule (style HUD Galaxie)
                Surface(
                    color = palette.surface,
                    shape = RoundedCornerShape(999.dp),
                    border = BorderStroke(1.dp, palette.border),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 12.dp, vertical = 6.dp)
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Box(
                            modifier = Modifier
                                .size(44.dp)
                                .clip(CircleShape)
                                .background(palette.pillLight)
                                .border(1.5.dp, palette.border, CircleShape)
                                .rotate(if (isPlaying) spinAngle else 0f),
                            contentAlignment = Alignment.Center
                        ) {
                            if (currentArtUri != null) {
                                AsyncImage(
                                    model = currentArtUri,
                                    imageLoader = imageLoader,
                                    contentDescription = null,
                                    contentScale = ContentScale.Crop,
                                    modifier = Modifier.fillMaxSize()
                                )
                            } else {
                                Icon(Icons.Default.MusicNote, contentDescription = null, tint = palette.muted, modifier = Modifier.size(20.dp))
                            }
                            Box(
                                modifier = Modifier
                                    .size(10.dp)
                                    .clip(CircleShape)
                                    .background(palette.bg)
                                    .border(1.dp, palette.border, CircleShape)
                            )
                        }
                        Spacer(Modifier.width(12.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(currentTitle, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, color = palette.fg)
                            if (currentArtist.isNotBlank()) {
                                Text(currentArtist, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = palette.muted)
                            }
                        }
                        IconButton(onClick = { controller?.seekToPrevious() }) {
                            Icon(Icons.Default.SkipPrevious, contentDescription = "Précédent", tint = palette.fg)
                        }
                        Surface(
                            color = palette.pillDark,
                            shape = CircleShape,
                            modifier = Modifier
                                .size(38.dp)
                                .clickable { if (controller?.isPlaying == true) controller.pause() else controller?.play() }
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    if (isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                                    contentDescription = "Lecture / Pause",
                                    tint = palette.pillDarkFg
                                )
                            }
                        }
                        IconButton(onClick = { controller?.seekToNext() }) {
                            Icon(Icons.Default.SkipNext, contentDescription = "Suivant", tint = palette.fg)
                        }
                    }
                }

                NavigationBar(containerColor = palette.surface) {
                    NavigationBarItem(selected = tab == 0, onClick = { tab = 0 }, icon = { Icon(Icons.Default.Album, null) }, label = { Text("Albums") })
                    NavigationBarItem(selected = tab == 1, onClick = { tab = 1 }, icon = { Icon(Icons.Default.Star, null) }, label = { Text("Favoris") })
                    NavigationBarItem(selected = tab == 2, onClick = { tab = 2 }, icon = { Icon(Icons.Default.History, null) }, label = { Text("Récents") })
                    NavigationBarItem(selected = tab == 3, onClick = { tab = 3 }, icon = { Icon(Icons.Default.QueueMusic, null) }, label = { Text("Playlists") })
                }
            }
        }
    ) { padding ->
        if (selectedTitle != null || tab == 1 || tab == 2) {
            LazyColumn(
                modifier = Modifier.fillMaxSize().padding(padding),
                contentPadding = PaddingValues(12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                itemsIndexed(tracks) { idx, t ->
                    Surface(
                        color = palette.surface,
                        shape = RoundedCornerShape(12.dp),
                        border = BorderStroke(1.dp, palette.border),
                        modifier = Modifier.fillMaxWidth().clickable { playList(tracks, idx) }
                    ) {
                        Row(
                            modifier = Modifier.padding(10.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            AsyncImage(
                                model = api.coverUrl(t.coverHash),
                                imageLoader = imageLoader,
                                contentDescription = null,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier
                                    .size(44.dp)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(palette.pillLight)
                            )
                            Spacer(Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(t.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, color = palette.fg)
                                Text("${t.artist} — ${t.album}", maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = palette.muted)
                            }
                            if (t.durationMs > 0) {
                                val sec = t.durationMs / 1000
                                Text("%d:%02d".format(sec / 60, sec % 60), style = MaterialTheme.typography.bodySmall, color = palette.muted)
                            }
                        }
                    }
                }
            }
        } else if (tab == 0) {
            LazyVerticalGrid(
                columns = GridCells.Fixed(2),
                modifier = Modifier.fillMaxSize().padding(padding),
                contentPadding = PaddingValues(12.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                items(albums) { a ->
                    Surface(
                        color = palette.surface,
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, palette.border),
                        modifier = Modifier.fillMaxWidth().clickable {
                            selectedTitle = a.title
                            scope.launch {
                                tracks = withContext(Dispatchers.IO) { runCatching { api.getAlbumTracks(a.id) }.getOrDefault(emptyList()) }
                            }
                        }
                    ) {
                        Column(modifier = Modifier.padding(10.dp)) {
                            AsyncImage(
                                model = api.coverUrl(a.coverHash),
                                imageLoader = imageLoader,
                                contentDescription = a.title,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .aspectRatio(1f)
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(palette.pillLight)
                            )
                            Spacer(Modifier.height(8.dp))
                            Text(a.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, color = palette.fg)
                            Text(a.artist, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = palette.muted)
                        }
                    }
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize().padding(padding),
                contentPadding = PaddingValues(12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                items(playlists) { p ->
                    Surface(
                        color = palette.surface,
                        shape = RoundedCornerShape(12.dp),
                        border = BorderStroke(1.dp, palette.border),
                        modifier = Modifier.fillMaxWidth().clickable {
                            selectedTitle = p.name
                            scope.launch {
                                tracks = withContext(Dispatchers.IO) { runCatching { api.getPlaylistTracks(p.id) }.getOrDefault(emptyList()) }
                            }
                        }
                    ) {
                        Row(
                            modifier = Modifier.padding(14.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(Icons.Default.QueueMusic, contentDescription = null, tint = palette.accent)
                            Spacer(Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(p.name, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, color = palette.fg)
                                Text("${p.trackCount} titres", style = MaterialTheme.typography.bodySmall, color = palette.muted)
                            }
                        }
                    }
                }
            }
        }
    }

    if (showThemeDialog) {
        AlertDialog(
            onDismissRequest = { showThemeDialog = false },
            containerColor = palette.surface,
            title = { Text("THÈME GALAXIE", style = MaterialTheme.typography.titleMedium, color = palette.fg) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Palettes.values.forEach { p ->
                        val active = p.id == palette.id
                        Surface(
                            color = if (active) palette.pillDark else palette.pillLight,
                            shape = RoundedCornerShape(999.dp),
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    onSelectTheme(p.id)
                                    showThemeDialog = false
                                }
                        ) {
                            Text(
                                p.label,
                                color = if (active) palette.pillDarkFg else palette.fg,
                                style = MaterialTheme.typography.labelMedium,
                                modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp)
                            )
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showThemeDialog = false }) { Text("Fermer", color = palette.accent) }
            }
        )
    }
}
