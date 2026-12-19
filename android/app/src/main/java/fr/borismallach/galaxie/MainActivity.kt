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
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.MoreExecutors
import fr.borismallach.galaxie.data.*
import fr.borismallach.galaxie.media.GalaxieMediaService
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private val BgDark = Color(0xFF0B222A)
private val SurfaceDark = Color(0xFF102E39)
private val AccentTeal = Color(0xFF2DD4BF)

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
            MaterialTheme(
                colorScheme = darkColorScheme(
                    primary = AccentTeal,
                    background = BgDark,
                    surface = SurfaceDark,
                    onBackground = Color(0xFFE6F4F1),
                    onSurface = Color(0xFFE6F4F1)
                )
            ) {
                GalaxieApp(api = api, controller = mediaControllerState.value)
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

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun GalaxieApp(api: GalaxieApi, controller: MediaController?) {
    var loggedIn by remember { mutableStateOf(api.store.isLoggedIn()) }

    if (!loggedIn) {
        LoginScreen(api = api, onLoggedIn = { loggedIn = true })
    } else {
        LibraryScreen(
            api = api,
            controller = controller,
            onLogout = {
                api.store.clear()
                controller?.stop()
                loggedIn = false
            }
        )
    }
}

@Composable
fun LoginScreen(api: GalaxieApi, onLoggedIn: () -> Unit) {
    val scope = rememberCoroutineScope()
    var url by remember { mutableStateOf(api.store.serverUrl.ifBlank { "https://galaxie.bowiz.fr" }) }
    var user by remember { mutableStateOf(api.store.username) }
    var pass by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(BgDark)
            .padding(24.dp),
        verticalArrangement = Arrangement.Center
    ) {
        Text("Galaxie", style = MaterialTheme.typography.headlineMedium, color = AccentTeal)
        Spacer(Modifier.height(16.dp))
        OutlinedTextField(
            value = url,
            onValueChange = { url = it },
            label = { Text("URL du serveur") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth()
        )
        Spacer(Modifier.height(8.dp))
        OutlinedTextField(
            value = user,
            onValueChange = { user = it },
            label = { Text("Utilisateur") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth()
        )
        Spacer(Modifier.height(8.dp))
        OutlinedTextField(
            value = pass,
            onValueChange = { pass = it },
            label = { Text("Mot de passe") },
            singleLine = true,
            visualTransformation = PasswordVisualTransformation(),
            modifier = Modifier.fillMaxWidth()
        )
        error?.let {
            Spacer(Modifier.height(8.dp))
            Text(it, color = Color(0xFFF87171))
        }
        Spacer(Modifier.height(16.dp))
        Button(
            onClick = {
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
            modifier = Modifier.fillMaxWidth()
        ) {
            Text(if (loading) "Connexion..." else "Se connecter")
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryScreen(api: GalaxieApi, controller: MediaController?, onLogout: () -> Unit) {
    val scope = rememberCoroutineScope()
    var tab by remember { mutableIntStateOf(0) }
    var albums by remember { mutableStateOf<List<AlbumDto>>(emptyList()) }
    var tracks by remember { mutableStateOf<List<TrackDto>>(emptyList()) }
    var playlists by remember { mutableStateOf<List<PlaylistDto>>(emptyList()) }
    var selectedTitle by remember { mutableStateOf<String?>(null) }

    var isPlaying by remember { mutableStateOf(false) }
    var currentTitle by remember { mutableStateOf("Aucune lecture") }
    var currentArtist by remember { mutableStateOf("") }

    DisposableEffect(controller) {
        val listener = object : Player.Listener {
            override fun onIsPlayingChanged(playing: Boolean) { isPlaying = playing }
            override fun onMediaMetadataChanged(meta: MediaMetadata) {
                currentTitle = meta.title?.toString() ?: "Galaxie"
                currentArtist = meta.artist?.toString() ?: ""
            }
        }
        controller?.let {
            isPlaying = it.isPlaying
            currentTitle = it.mediaMetadata.title?.toString() ?: "Aucune lecture"
            currentArtist = it.mediaMetadata.artist?.toString() ?: ""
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

    Scaffold(
        containerColor = BgDark,
        topBar = {
            TopAppBar(
                title = { Text(selectedTitle ?: "Galaxie", maxLines = 1, overflow = TextOverflow.Ellipsis) },
                navigationIcon = {
                    if (selectedTitle != null) {
                        IconButton(onClick = { selectedTitle = null }) {
                            Icon(Icons.Default.ArrowBack, contentDescription = "Retour")
                        }
                    }
                },
                actions = {
                    IconButton(onClick = onLogout) {
                        Icon(Icons.Default.Logout, contentDescription = "Déconnexion")
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = SurfaceDark)
            )
        },
        bottomBar = {
            Column {
                // Mini-lecteur connecté au MediaController (Media3)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(SurfaceDark)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(currentTitle, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                        if (currentArtist.isNotBlank()) {
                            Text(currentArtist, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = Color(0xFF7FA6B0))
                        }
                    }
                    IconButton(onClick = { controller?.seekToPrevious() }) {
                        Icon(Icons.Default.SkipPrevious, contentDescription = "Précédent")
                    }
                    IconButton(onClick = {
                        if (controller?.isPlaying == true) controller.pause() else controller?.play()
                    }) {
                        Icon(if (isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow, contentDescription = "Lecture / Pause", tint = AccentTeal)
                    }
                    IconButton(onClick = { controller?.seekToNext() }) {
                        Icon(Icons.Default.SkipNext, contentDescription = "Suivant")
                    }
                }
                NavigationBar(containerColor = SurfaceDark) {
                    NavigationBarItem(selected = tab == 0, onClick = { tab = 0 }, icon = { Icon(Icons.Default.Album, null) }, label = { Text("Albums") })
                    NavigationBarItem(selected = tab == 1, onClick = { tab = 1 }, icon = { Icon(Icons.Default.Star, null) }, label = { Text("Favoris") })
                    NavigationBarItem(selected = tab == 2, onClick = { tab = 2 }, icon = { Icon(Icons.Default.History, null) }, label = { Text("Récents") })
                    NavigationBarItem(selected = tab == 3, onClick = { tab = 3 }, icon = { Icon(Icons.Default.QueueMusic, null) }, label = { Text("Playlists") })
                }
            }
        }
    ) { padding ->
        LazyColumn(modifier = Modifier.fillMaxSize().padding(padding)) {
            if (selectedTitle != null || tab == 1 || tab == 2) {
                itemsIndexed(tracks) { idx, t ->
                    ListItem(
                        headlineContent = { Text(t.title, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        supportingContent = { Text("${t.artist} — ${t.album}", maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        modifier = Modifier.clickable { playList(tracks, idx) }
                    )
                }
            } else if (tab == 0) {
                items(albums) { a ->
                    ListItem(
                        headlineContent = { Text(a.title, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        supportingContent = { Text(a.artist, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        modifier = Modifier.clickable {
                            selectedTitle = a.title
                            scope.launch {
                                tracks = withContext(Dispatchers.IO) { runCatching { api.getAlbumTracks(a.id) }.getOrDefault(emptyList()) }
                            }
                        }
                    )
                }
            } else {
                items(playlists) { p ->
                    ListItem(
                        headlineContent = { Text(p.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        supportingContent = { Text("${p.trackCount} titres") },
                        modifier = Modifier.clickable {
                            selectedTitle = p.name
                            scope.launch {
                                tracks = withContext(Dispatchers.IO) { runCatching { api.getPlaylistTracks(p.id) }.getOrDefault(emptyList()) }
                            }
                        }
                    )
                }
            }
        }
    }
}
