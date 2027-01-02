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
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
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
import fr.borismallach.galaxie.ui.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

enum class NavSection(val title: String) {
    ALBUMS("Albums"),
    SEARCH("Rechercher"),
    ALL_SONGS("Tous les titres"),
    ARTISTS("Artistes"),
    GENRES("Genres"),
    YEARS("Années"),
    STATS("Statistiques"),
    PLAYLISTS("Toutes les playlists"),
    SMART_PLAYLISTS("Playlists intelligentes"),
    FAVORITES("Favoris"),
    RECENT("Écoutés récemment"),
    SETTINGS("Paramètres")
}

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
            val palette = GalaxiePalettes[themeId] ?: GalaxiePalettes.getValue("bowiz")
            val scheme = if (palette.isDark) {
                darkColorScheme(
                    primary = palette.pillDark, onPrimary = palette.pillDarkFg,
                    background = palette.bg, onBackground = palette.fg,
                    surface = palette.surface, onSurface = palette.fg, outline = palette.border
                )
            } else {
                lightColorScheme(
                    primary = palette.pillDark, onPrimary = palette.pillDarkFg,
                    background = palette.bg, onBackground = palette.fg,
                    surface = palette.surface, onSurface = palette.fg, outline = palette.border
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

    private fun ensureControllerConnected() {
        val current = mediaControllerState.value
        if (current != null && current.isConnected) return
        controllerFuture?.let { MediaController.releaseFuture(it) }
        val token = SessionToken(this, ComponentName(this, GalaxieMediaService::class.java))
        val future = MediaController.Builder(this, token).buildAsync()
        controllerFuture = future
        future.addListener({
            val ctrl = runCatching { future.get() }.getOrNull()
            if (ctrl != null && ctrl.isConnected) {
                mediaControllerState.value = ctrl
            }
        }, ContextCompat.getMainExecutor(this))
    }

    override fun onStart() {
        super.onStart()
        ensureControllerConnected()
    }

    override fun onDestroy() {
        controllerFuture?.let { MediaController.releaseFuture(it) }
        controllerFuture = null
        mediaControllerState.value = null
        super.onDestroy()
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
    var url by remember { mutableStateOf(api.store.serverUrl) }
    var user by remember { mutableStateOf(api.store.username) }
    var pass by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }

    Box(
        modifier = Modifier.fillMaxSize().background(palette.bg).padding(20.dp),
        contentAlignment = Alignment.Center
    ) {
        Surface(
            color = palette.surface,
            shape = RoundedCornerShape(18.dp),
            border = BorderStroke(1.dp, palette.border),
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(modifier = Modifier.padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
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
                    value = url, onValueChange = { url = it },
                    label = { Text("URL du serveur") },
                    placeholder = { Text("https://musique.exemple.fr") },
                    singleLine = true, modifier = Modifier.fillMaxWidth()
                )
                if (url.trim().lowercase().startsWith("http://")) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "⚠️ Connexion non chiffrée (http) : ta session transite en clair sur le réseau. Privilégie https dès que possible.",
                        color = Color(0xFFFBBF24),
                        style = MaterialTheme.typography.bodySmall
                    )
                }
                Spacer(Modifier.height(10.dp))
                OutlinedTextField(
                    value = user, onValueChange = { user = it },
                    label = { Text("Utilisateur") },
                    singleLine = true, modifier = Modifier.fillMaxWidth()
                )
                Spacer(Modifier.height(10.dp))
                OutlinedTextField(
                    value = pass, onValueChange = { pass = it },
                    label = { Text("Mot de passe") },
                    singleLine = true, visualTransformation = PasswordVisualTransformation(),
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
        ImageLoader.Builder(context).okHttpClient(api.httpClient).build()
    }
    val scope = rememberCoroutineScope()
    val drawerState = rememberDrawerState(DrawerValue.Closed)

    var section by remember { mutableStateOf(NavSection.ALBUMS) }
    var subTitle by remember { mutableStateOf<String?>(null) }
    var subAlbums by remember { mutableStateOf<List<AlbumDto>?>(null) }
    var subTracks by remember { mutableStateOf<List<TrackDto>?>(null) }

    var albums by remember { mutableStateOf<List<AlbumDto>>(emptyList()) }
    var tracks by remember { mutableStateOf<List<TrackDto>>(emptyList()) }
    var artists by remember { mutableStateOf<List<ArtistDto>>(emptyList()) }
    var genres by remember { mutableStateOf<List<GenreDto>>(emptyList()) }
    var years by remember { mutableStateOf<List<YearDto>>(emptyList()) }
    var playlists by remember { mutableStateOf<List<PlaylistDto>>(emptyList()) }
    var smartPlaylists by remember { mutableStateOf<List<SmartPlaylistDto>>(emptyList()) }
    var stats by remember { mutableStateOf<StatsDto?>(null) }
    var searchQuery by remember { mutableStateOf("") }
    var searchResult by remember { mutableStateOf<SearchResultDto?>(null) }

    var isPlaying by remember { mutableStateOf(false) }
    var currentTitle by remember { mutableStateOf("Aucune lecture") }
    var currentArtist by remember { mutableStateOf("") }
    var currentSpecs by remember { mutableStateOf("") }
    var currentArtUri by remember { mutableStateOf<Uri?>(null) }
    var useGlobeView by remember { mutableStateOf(true) }
    var sleepMinutesLeft by remember { mutableIntStateOf(0) }

    LaunchedEffect(sleepMinutesLeft) {
        if (sleepMinutesLeft > 0) {
            delay(60_000L)
            sleepMinutesLeft -= 1
            if (sleepMinutesLeft == 0) {
                controller?.pause()
            }
        }
    }

    DisposableEffect(controller) {
        val listener = object : Player.Listener {
            override fun onIsPlayingChanged(playing: Boolean) { isPlaying = playing }
            override fun onMediaMetadataChanged(meta: MediaMetadata) {
                currentTitle = meta.title?.toString() ?: "Galaxie"
                currentArtist = meta.artist?.toString() ?: ""
                currentSpecs = meta.subtitle?.toString() ?: ""
                currentArtUri = meta.artworkUri
            }
        }
        controller?.let {
            isPlaying = it.isPlaying
            currentTitle = it.mediaMetadata.title?.toString() ?: "Aucune lecture"
            currentArtist = it.mediaMetadata.artist?.toString() ?: ""
            currentSpecs = it.mediaMetadata.subtitle?.toString() ?: ""
            currentArtUri = it.mediaMetadata.artworkUri
            it.addListener(listener)
        }
        onDispose { controller?.removeListener(listener) }
    }

    LaunchedEffect(section) {
        subTitle = null
        subAlbums = null
        subTracks = null
        withContext(Dispatchers.IO) {
            runCatching {
                when (section) {
                    NavSection.ALBUMS -> albums = api.getAlbums()
                    NavSection.ALL_SONGS -> tracks = api.getAllTracks()
                    NavSection.ARTISTS -> artists = api.getArtists()
                    NavSection.GENRES -> genres = api.getGenres()
                    NavSection.YEARS -> years = api.getYears()
                    NavSection.STATS -> stats = api.getStats()
                    NavSection.PLAYLISTS -> playlists = api.getPlaylists()
                    NavSection.SMART_PLAYLISTS -> smartPlaylists = api.getSmartPlaylists()
                    NavSection.FAVORITES -> tracks = api.getFavorites()
                    NavSection.RECENT -> tracks = api.getRecent()
                    else -> Unit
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
                        .setSubtitle(t.audioSpecs())
                        .setAlbumTitle(t.album)
                        .setArtworkUri(api.coverUrl(t.coverHash)?.let(Uri::parse))
                        .build()
                )
                .build()
        }
        ctrl.setMediaItems(items, startIndex, 0L)
        ctrl.prepare()
        ctrl.play()
        val first = list.getOrNull(startIndex)
        if (first != null) {
            scope.launch(Dispatchers.IO) { api.markPlayed(first.id) }
        }
    }

    fun navigateTo(target: NavSection) {
        section = target
        scope.launch { drawerState.close() }
    }


    ModalNavigationDrawer(
        drawerState = drawerState,
        drawerContent = {
            ModalDrawerSheet(
                drawerContainerColor = palette.surface,
                drawerContentColor = palette.fg,
                modifier = Modifier.width(290.dp)
            ) {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp, vertical = 16.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    item {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 8.dp)
                        ) {
                            Image(
                                painter = painterResource(id = R.drawable.ic_galaxie_logo),
                                contentDescription = null,
                                modifier = Modifier.size(28.dp).clip(CircleShape)
                            )
                            Text("GALAXIE", style = MaterialTheme.typography.titleMedium, color = palette.fg)
                        }
                    }
                    item { DrawerSectionHeader("TA BIBLIOTHÈQUE", palette) }
                    item { DrawerNavRow("Rechercher", Icons.Default.Search, section == NavSection.SEARCH, palette) { navigateTo(NavSection.SEARCH) } }
                    item { DrawerNavRow("Tous les titres", Icons.Default.MusicNote, section == NavSection.ALL_SONGS, palette) { navigateTo(NavSection.ALL_SONGS) } }
                    item { DrawerNavRow("Albums", Icons.Default.Album, section == NavSection.ALBUMS, palette) { navigateTo(NavSection.ALBUMS) } }
                    item { DrawerNavRow("Artistes", Icons.Default.Mic, section == NavSection.ARTISTS, palette) { navigateTo(NavSection.ARTISTS) } }
                    item { DrawerNavRow("Genres", Icons.Default.Label, section == NavSection.GENRES, palette) { navigateTo(NavSection.GENRES) } }
                    item { DrawerNavRow("Années", Icons.Default.CalendarMonth, section == NavSection.YEARS, palette) { navigateTo(NavSection.YEARS) } }
                    item { DrawerNavRow("Statistiques", Icons.Default.ShowChart, section == NavSection.STATS, palette) { navigateTo(NavSection.STATS) } }

                    item { DrawerSectionHeader("PLAYLISTS", palette) }
                    item { DrawerNavRow("Toutes les playlists", Icons.Default.QueueMusic, section == NavSection.PLAYLISTS, palette) { navigateTo(NavSection.PLAYLISTS) } }
                    item { DrawerNavRow("Playlists intelligentes", Icons.Default.AutoAwesome, section == NavSection.SMART_PLAYLISTS, palette) { navigateTo(NavSection.SMART_PLAYLISTS) } }
                    item { DrawerNavRow("Favoris", Icons.Default.Star, section == NavSection.FAVORITES, palette) { navigateTo(NavSection.FAVORITES) } }
                    item { DrawerNavRow("Écoutés récemment", Icons.Default.History, section == NavSection.RECENT, palette) { navigateTo(NavSection.RECENT) } }

                    item { DrawerSectionHeader("GESTION", palette) }
                    item { DrawerNavRow("Paramètres", Icons.Default.Settings, section == NavSection.SETTINGS, palette) { navigateTo(NavSection.SETTINGS) } }
                    item { DrawerNavRow("Déconnexion", Icons.Default.Logout, false, palette) { scope.launch { drawerState.close() }; onLogout() } }
                }
            }
        }
    ) {
        Scaffold(
            containerColor = palette.bg,
            topBar = {
                TopAppBar(
                    title = {
                        Text(
                            (subTitle ?: section.title).uppercase(),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.titleMedium,
                            color = palette.fg
                        )
                    },
                    navigationIcon = {
                        if (subTitle != null) {
                            IconButton(onClick = {
                                if (subTracks != null && subAlbums != null) {
                                    subTracks = null
                                } else {
                                    subTitle = null
                                    subAlbums = null
                                    subTracks = null
                                }
                            }) {
                                Icon(Icons.Default.ArrowBack, "Retour", tint = palette.fg)
                            }
                        } else {
                            IconButton(onClick = { scope.launch { drawerState.open() } }) {
                                Icon(Icons.Default.Menu, "Menu", tint = palette.fg)
                            }
                        }
                    },
                    actions = {
                        if (section == NavSection.ALBUMS && subTitle == null) {
                            IconButton(onClick = { useGlobeView = !useGlobeView }) {
                                Icon(
                                    if (useGlobeView) Icons.Default.GridView else Icons.Default.Public,
                                    if (useGlobeView) "Vue grille" else "Vue globe 3D",
                                    tint = palette.accent
                                )
                            }
                        }
                        IconButton(onClick = { section = NavSection.SEARCH }) {
                            Icon(Icons.Default.Search, "Rechercher", tint = palette.fg)
                        }
                    },
                    colors = TopAppBarDefaults.topAppBarColors(containerColor = palette.surface)
                )
            },
            bottomBar = {
                WebStylePlayerBar(
                    api = api,
                    controller = controller,
                    imageLoader = imageLoader,
                    palette = palette,
                    isPlaying = isPlaying,
                    title = currentTitle,
                    artist = currentArtist,
                    specs = currentSpecs,
                    artUri = currentArtUri
                )
            }
        ) { padding ->
            Box(modifier = Modifier.fillMaxSize().padding(padding)) {
                when {
                    subTracks != null -> TrackListView(subTracks!!, api, imageLoader, palette, ::playList)
                    subAlbums != null -> AlbumGridView(subAlbums!!, api, imageLoader, palette) { album ->
                        subTitle = album.title
                        scope.launch {
                            subTracks = withContext(Dispatchers.IO) { runCatching { api.getAlbumTracks(album.id) }.getOrDefault(emptyList()) }
                        }
                    }
                    section == NavSection.ALBUMS -> {
                        val openAlbum: (AlbumDto) -> Unit = { album ->
                            subTitle = album.title
                            scope.launch {
                                subTracks = withContext(Dispatchers.IO) { runCatching { api.getAlbumTracks(album.id) }.getOrDefault(emptyList()) }
                            }
                        }
                        if (useGlobeView) {
                            GlobeView(albums, api, imageLoader, palette, openAlbum)
                        } else {
                            AlbumGridView(albums, api, imageLoader, palette, openAlbum)
                        }
                    }
                    section == NavSection.ALL_SONGS || section == NavSection.FAVORITES || section == NavSection.RECENT ->
                        TrackListView(tracks, api, imageLoader, palette, ::playList)
                    section == NavSection.ARTISTS -> ImageListView(
                        items = artists.map { ImageRowData(it.name, "${it.albumCount} album(s)", api.coverUrl(it.imageHash)) },
                        api = api,
                        imageLoader = imageLoader,
                        palette = palette,
                        onClick = { idx ->
                            val a = artists[idx]
                            subTitle = a.name
                            scope.launch {
                                subAlbums = withContext(Dispatchers.IO) { runCatching { api.getArtistAlbums(a.id) }.getOrDefault(emptyList()) }
                            }
                        }
                    )
                    section == NavSection.GENRES -> ImageListView(
                        items = genres.map { ImageRowData(it.name, "${it.count} album(s)", api.coverUrl(it.coverHash)) },
                        api = api,
                        imageLoader = imageLoader,
                        palette = palette,
                        onClick = { idx ->
                            val g = genres[idx]
                            subTitle = g.name
                            scope.launch {
                                subAlbums = withContext(Dispatchers.IO) { runCatching { api.getGenreAlbums(g.name) }.getOrDefault(emptyList()) }
                            }
                        }
                    )
                    section == NavSection.YEARS -> ImageListView(
                        items = years.map { ImageRowData(it.year.toString(), "${it.count} album(s)", api.coverUrl(it.coverHash)) },
                        api = api,
                        imageLoader = imageLoader,
                        palette = palette,
                        onClick = { idx ->
                            val y = years[idx]
                            subTitle = y.year.toString()
                            scope.launch {
                                subAlbums = withContext(Dispatchers.IO) { runCatching { api.getYearAlbums(y.year) }.getOrDefault(emptyList()) }
                            }
                        }
                    )
                    section == NavSection.PLAYLISTS -> ImageListView(
                        items = playlists.map { ImageRowData(it.name, "${it.trackCount} titre(s)", api.coverUrl(it.coverHash)) },
                        api = api,
                        imageLoader = imageLoader,
                        palette = palette,
                        onClick = { idx ->
                            val p = playlists[idx]
                            subTitle = p.name
                            scope.launch {
                                subTracks = withContext(Dispatchers.IO) { runCatching { api.getPlaylistTracks(p.id) }.getOrDefault(emptyList()) }
                            }
                        }
                    )
                    section == NavSection.SMART_PLAYLISTS -> SimpleListView(
                        items = smartPlaylists.map { it.name to it.description },
                        palette = palette,
                        onClick = { idx ->
                            val sp = smartPlaylists[idx]
                            subTitle = sp.name
                            scope.launch {
                                subTracks = withContext(Dispatchers.IO) { runCatching { api.getSmartPlaylistTracks(sp.key) }.getOrDefault(emptyList()) }
                            }
                        }
                    )
                    section == NavSection.SEARCH -> {
                        Column(modifier = Modifier.fillMaxSize().padding(12.dp)) {
                            OutlinedTextField(
                                value = searchQuery,
                                onValueChange = { q ->
                                    searchQuery = q
                                    if (q.trim().length >= 2) {
                                        scope.launch {
                                            searchResult = withContext(Dispatchers.IO) { runCatching { api.search(q.trim()) }.getOrNull() }
                                        }
                                    } else {
                                        searchResult = null
                                    }
                                },
                                label = { Text("Rechercher un artiste, album ou titre") },
                                singleLine = true,
                                modifier = Modifier.fillMaxWidth()
                            )
                            Spacer(Modifier.height(10.dp))
                            val res = searchResult
                            if (res != null) {
                                if (res.albums.isNotEmpty()) {
                                    Text("ALBUMS", style = MaterialTheme.typography.labelMedium, color = palette.muted, modifier = Modifier.padding(start = 4.dp, bottom = 6.dp))
                                    ImageListView(
                                        items = res.albums.map { al ->
                                            ImageRowData(al.title, al.artist + (al.year?.let { " · $it" } ?: ""), api.coverUrl(al.coverHash))
                                        },
                                        api = api,
                                        imageLoader = imageLoader,
                                        palette = palette,
                                        onClick = { idx -> openAlbum(res.albums[idx]) }
                                    )
                                    Spacer(Modifier.height(10.dp))
                                    Text("TITRES", style = MaterialTheme.typography.labelMedium, color = palette.muted, modifier = Modifier.padding(start = 4.dp, bottom = 6.dp))
                                }
                                TrackListView(res.tracks, api, imageLoader, palette, ::playList)
                            }
                        }
                    }
                    section == NavSection.STATS -> {
                        val s = stats
                        Column(modifier = Modifier.fillMaxSize().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            if (s != null) {
                                StatCard("TITRES", s.totalTracks.toString(), palette)
                                StatCard("ALBUMS", s.totalAlbums.toString(), palette)
                                StatCard("ARTISTES", s.totalArtists.toString(), palette)
                                val hours = s.totalDurationMs / 3600000
                                StatCard("DURÉE TOTALE", "${hours}h", palette)
                            }
                        }
                    }
                    section == NavSection.SETTINGS -> SettingsScreen(
                        api = api,
                        palette = palette,
                        sleepMinutesLeft = sleepMinutesLeft,
                        onSetSleepTimer = { sleepMinutesLeft = it },
                        onSelectTheme = onSelectTheme,
                        onLogout = onLogout
                    )
                }
            }
        }
    }


}

@Composable
private fun DrawerSectionHeader(label: String, palette: GalaxiePalette) {
    Text(
        label,
        style = MaterialTheme.typography.labelMedium,
        color = palette.muted,
        modifier = Modifier.padding(start = 10.dp, top = 14.dp, bottom = 6.dp)
    )
}

@Composable
private fun DrawerNavRow(label: String, icon: ImageVector, selected: Boolean, palette: GalaxiePalette, onClick: () -> Unit) {
    Surface(
        color = if (selected) palette.pillLight else Color.Transparent,
        shape = RoundedCornerShape(10.dp),
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Icon(icon, null, tint = if (selected) palette.accent else palette.muted, modifier = Modifier.size(18.dp))
            Text(label, style = MaterialTheme.typography.bodyMedium, color = palette.fg)
        }
    }
}

@Composable
private fun AlbumGridView(
    albums: List<AlbumDto>,
    api: GalaxieApi,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    onAlbumClick: (AlbumDto) -> Unit
) {
    LazyVerticalGrid(
        columns = GridCells.Fixed(2),
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(12.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        items(albums) { a ->
            Surface(
                color = palette.surface,
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, palette.border),
                modifier = Modifier.fillMaxWidth().clickable { onAlbumClick(a) }
            ) {
                Column(modifier = Modifier.padding(10.dp)) {
                    AsyncImage(
                        model = api.coverUrl(a.coverHash),
                        imageLoader = imageLoader,
                        contentDescription = a.title,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxWidth().aspectRatio(1f).clip(RoundedCornerShape(10.dp)).background(palette.pillLight)
                    )
                    Spacer(Modifier.height(8.dp))
                    Text(a.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, color = palette.fg)
                    Text(a.artist, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = palette.muted)
                }
            }
        }
    }
}

@Composable
private fun TrackListView(
    tracks: List<TrackDto>,
    api: GalaxieApi,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    onPlay: (List<TrackDto>, Int) -> Unit
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        itemsIndexed(tracks) { idx, t ->
            Surface(
                color = palette.surface,
                shape = RoundedCornerShape(12.dp),
                border = BorderStroke(1.dp, palette.border),
                modifier = Modifier.fillMaxWidth().clickable { onPlay(tracks, idx) }
            ) {
                Row(modifier = Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                    AsyncImage(
                        model = api.coverUrl(t.coverHash),
                        imageLoader = imageLoader,
                        contentDescription = null,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.size(44.dp).clip(RoundedCornerShape(8.dp)).background(palette.pillLight)
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(t.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, color = palette.fg)
                        Text(
                            listOfNotNull("${t.artist} — ${t.album}", t.audioSpecs()).joinToString("  ·  "),
                            maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = palette.muted
                        )
                    }
                    if (t.durationMs > 0) {
                        Text(formatDuration(t.durationMs), style = MaterialTheme.typography.bodySmall, color = palette.muted)
                    }
                }
            }
        }
    }
}

private data class ImageRowData(val title: String, val sub: String, val imageUrl: String?)

@Composable
private fun ImageListView(
    items: List<ImageRowData>,
    api: GalaxieApi,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    onClick: (Int) -> Unit
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        itemsIndexed(items) { idx, it ->
            Surface(
                color = palette.surface,
                shape = RoundedCornerShape(12.dp),
                border = BorderStroke(1.dp, palette.border),
                modifier = Modifier.fillMaxWidth().clickable { onClick(idx) }
            ) {
                Row(modifier = Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (it.imageUrl != null) {
                        AsyncImage(
                            model = it.imageUrl,
                            imageLoader = imageLoader,
                            contentDescription = it.title,
                            contentScale = ContentScale.Crop,
                            modifier = Modifier.size(44.dp).clip(RoundedCornerShape(8.dp)).background(palette.pillLight)
                        )
                    } else {
                        Box(
                            modifier = Modifier.size(44.dp).clip(RoundedCornerShape(8.dp)).background(palette.pillLight),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(Icons.Default.MusicNote, null, tint = palette.muted, modifier = Modifier.size(20.dp))
                        }
                    }
                    Spacer(Modifier.width(12.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(it.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, color = palette.fg)
                        Text(it.sub, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = palette.muted)
                    }
                }
            }
        }
    }
}

@Composable
private fun SimpleListView(items: List<Pair<String, String>>, palette: GalaxiePalette, onClick: (Int) -> Unit) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        itemsIndexed(items) { idx, (title, sub) ->
            Surface(
                color = palette.surface,
                shape = RoundedCornerShape(12.dp),
                border = BorderStroke(1.dp, palette.border),
                modifier = Modifier.fillMaxWidth().clickable { onClick(idx) }
            ) {
                Column(modifier = Modifier.padding(14.dp)) {
                    Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, color = palette.fg)
                    if (sub.isNotBlank()) {
                        Text(sub, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = palette.muted)
                    }
                }
            }
        }
    }
}

@Composable
private fun StatCard(label: String, value: String, palette: GalaxiePalette) {
    Surface(
        color = palette.surface,
        shape = RoundedCornerShape(14.dp),
        border = BorderStroke(1.dp, palette.border),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier.padding(18.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(label, style = MaterialTheme.typography.labelMedium, color = palette.muted)
            Text(value, style = MaterialTheme.typography.headlineMedium, color = palette.accent)
        }
    }
}
