package fr.borismallach.galaxie.media

import android.net.Uri
import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.util.UnstableApi
import androidx.media3.database.StandaloneDatabaseProvider
import androidx.media3.datasource.cache.CacheDataSource
import androidx.media3.datasource.cache.LeastRecentlyUsedCacheEvictor
import androidx.media3.datasource.cache.SimpleCache
import androidx.media3.datasource.DataSourceBitmapLoader
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.session.CacheBitmapLoader
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.MoreExecutors
import com.google.common.util.concurrent.SettableFuture
import fr.borismallach.galaxie.data.GalaxieApi
import fr.borismallach.galaxie.data.TrackDto
import fr.borismallach.galaxie.data.audioSpecs
import java.io.File
import java.util.concurrent.Executors

@OptIn(UnstableApi::class)
class GalaxieMediaService : MediaLibraryService() {

    private lateinit var api: GalaxieApi
    private lateinit var player: ExoPlayer
    private var mediaCache: SimpleCache? = null
    private var mediaLibrarySession: MediaLibrarySession? = null
    private val ioExecutor = Executors.newSingleThreadExecutor()

    companion object {
        const val ROOT_ID = "galaxie_root"
        const val NODE_ALBUMS = "node_albums"
        const val NODE_ARTISTS = "node_artists"
        const val NODE_GENRES = "node_genres"
        const val NODE_PLAYLISTS = "node_playlists"
        const val NODE_SMART_PLAYLISTS = "node_smart_playlists"
        const val NODE_FAVORITES = "node_favorites"
        const val NODE_RECENT = "node_recent"
        const val NODE_RANDOM = "node_random"
    }

    override fun onCreate() {
        super.onCreate()
        api = GalaxieApi(this)

        val cacheDir = File(cacheDir, "galaxie_audio_cache")
        val evictor = LeastRecentlyUsedCacheEvictor(512L * 1024L * 1024L) // 512 Mo
        val dbProvider = StandaloneDatabaseProvider(this)
        mediaCache = SimpleCache(cacheDir, evictor, dbProvider)

        val upstreamFactory = OkHttpDataSource.Factory(api.httpClient)
        val cacheDataSourceFactory = CacheDataSource.Factory()
            .setCache(mediaCache!!)
            .setUpstreamDataSourceFactory(upstreamFactory)
            .setFlags(CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR)

        val audioAttrs = AudioAttributes.Builder()
            .setUsage(C.USAGE_MEDIA)
            .setContentType(C.AUDIO_CONTENT_TYPE_MUSIC)
            .build()

        player = ExoPlayer.Builder(this)
            .setMediaSourceFactory(DefaultMediaSourceFactory(cacheDataSourceFactory))
            .setAudioAttributes(audioAttrs, true)
            .setHandleAudioBecomingNoisy(true)
            .build()

        val bitmapLoader = CacheBitmapLoader(
            DataSourceBitmapLoader(
                MoreExecutors.listeningDecorator(ioExecutor),
                upstreamFactory
            )
        )

        mediaLibrarySession = MediaLibrarySession.Builder(this, player, LibraryCallback())
            .setBitmapLoader(bitmapLoader)
            .build()
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? =
        mediaLibrarySession

    override fun onDestroy() {
        mediaLibrarySession?.release()
        mediaLibrarySession = null
        player.release()
        mediaCache?.release()
        mediaCache = null
        ioExecutor.shutdown()
        super.onDestroy()
    }

    private fun browsableItem(id: String, title: String, subtitle: String? = null, artUri: Uri? = null): MediaItem {
        val meta = MediaMetadata.Builder()
            .setTitle(title)
            .setSubtitle(subtitle)
            .setArtworkUri(artUri)
            .setIsBrowsable(true)
            .setIsPlayable(false)
            .build()
        return MediaItem.Builder().setMediaId(id).setMediaMetadata(meta).build()
    }

    private fun trackToMediaItem(t: TrackDto): MediaItem {
        val meta = MediaMetadata.Builder()
            .setTitle(t.title)
            .setArtist(t.artist)
            // Sous-titre avec specs audio (ex. « HI-RES · FLAC · 24-bit · 96 kHz »),
            // affiché par Android Auto sous le titre.
            .setSubtitle(t.audioSpecs())
            .setAlbumTitle(t.album)
            .setArtworkUri(api.coverUrl(t.coverHash)?.let(Uri::parse))
            .setIsBrowsable(false)
            .setIsPlayable(true)
            .build()
        return MediaItem.Builder()
            .setMediaId("track:${t.id}")
            .setUri(api.streamUrl(t.id))
            .setMediaMetadata(meta)
            .build()
    }

    private inner class LibraryCallback : MediaLibrarySession.Callback {

        override fun onGetLibraryRoot(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            params: LibraryParams?
        ): ListenableFuture<LibraryResult<MediaItem>> {
            val root = browsableItem(ROOT_ID, "Galaxie")
            return Futures.immediateFuture(LibraryResult.ofItem(root, params))
        }

        override fun onGetChildren(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            parentId: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> {
            val future = SettableFuture.create<LibraryResult<ImmutableList<MediaItem>>>()
            ioExecutor.execute {
                try {
                    val items: List<MediaItem> = when {
                        parentId == ROOT_ID -> listOf(
                            browsableItem(NODE_ALBUMS, "Albums"),
                            browsableItem(NODE_ARTISTS, "Artistes"),
                            browsableItem(NODE_GENRES, "Genres"),
                            browsableItem(NODE_PLAYLISTS, "Playlists"),
                            browsableItem(NODE_SMART_PLAYLISTS, "Playlists intelligentes"),
                            browsableItem(NODE_FAVORITES, "Favoris"),
                            browsableItem(NODE_RECENT, "Écoutés récemment"),
                            browsableItem(NODE_RANDOM, "Aléatoire")
                        )
                        !api.store.isLoggedIn() -> emptyList()
                        parentId == NODE_ALBUMS -> api.getAlbums().map {
                            browsableItem("album:${it.id}", it.title, it.artist, api.coverUrl(it.coverHash)?.let(Uri::parse))
                        }
                        parentId == NODE_ARTISTS -> api.getArtists().map {
                            browsableItem("artist:${it.id}", it.name, "${it.albumCount} album(s)", api.coverUrl(it.imageHash)?.let(Uri::parse))
                        }
                        parentId == NODE_GENRES -> api.getGenres().map {
                            browsableItem("genre:${it.name}", it.name, "${it.count} album(s)", api.coverUrl(it.coverHash)?.let(Uri::parse))
                        }
                        parentId == NODE_PLAYLISTS -> api.getPlaylists().map {
                            browsableItem("playlist:${it.id}", it.name, "${it.trackCount} titres", api.coverUrl(it.coverHash)?.let(Uri::parse))
                        }
                        parentId == NODE_SMART_PLAYLISTS -> api.getSmartPlaylists().map {
                            browsableItem("smart:${it.key}", it.name, it.description)
                        }
                        parentId == NODE_FAVORITES -> api.getFavorites().map(::trackToMediaItem)
                        parentId == NODE_RECENT -> api.getRecent().map(::trackToMediaItem)
                        parentId == NODE_RANDOM -> api.getRandomTracks().map(::trackToMediaItem)
                        parentId.startsWith("artist:") -> {
                            val id = parentId.removePrefix("artist:").toLong()
                            api.getArtistAlbums(id).map {
                                browsableItem("album:${it.id}", it.title, it.artist, api.coverUrl(it.coverHash)?.let(Uri::parse))
                            }
                        }
                        parentId.startsWith("genre:") -> {
                            val name = parentId.removePrefix("genre:")
                            api.getGenreAlbums(name).map {
                                browsableItem("album:${it.id}", it.title, it.artist, api.coverUrl(it.coverHash)?.let(Uri::parse))
                            }
                        }
                        parentId.startsWith("album:") -> {
                            val id = parentId.removePrefix("album:").toLong()
                            api.getAlbumTracks(id).map(::trackToMediaItem)
                        }
                        parentId.startsWith("playlist:") -> {
                            val id = parentId.removePrefix("playlist:").toLong()
                            api.getPlaylistTracks(id).map(::trackToMediaItem)
                        }
                        parentId.startsWith("smart:") -> {
                            val key = parentId.removePrefix("smart:")
                            api.getSmartPlaylistTracks(key).map(::trackToMediaItem)
                        }
                        else -> emptyList()
                    }
                    future.set(LibraryResult.ofItemList(ImmutableList.copyOf(items), params))
                } catch (_: Exception) {
                    future.set(LibraryResult.ofItemList(ImmutableList.of(), params))
                }
            }
            return future
        }

        override fun onAddMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>
        ): ListenableFuture<MutableList<MediaItem>> {
            val future = SettableFuture.create<MutableList<MediaItem>>()
            ioExecutor.execute {
                val resolved = mutableListOf<MediaItem>()
                var expanded = false
                val first = mediaItems.firstOrNull()
                // Auto n'envoie qu'un seul titre quand on lance une lecture depuis la
                // navigation : sans file, Auto masque le bouton « suivant ». On reconstruit
                // la file de l'album complet (titre cliqué en premier, puis le reste de
                // l'album dans l'ordre), comme le fait l'app avec playList().
                if (mediaItems.size == 1 && first != null && first.localConfiguration == null && first.mediaId.startsWith("track:")) {
                    try {
                        val id = first.mediaId.removePrefix("track:").toLong()
                        val clicked = api.getTrack(id)
                        resolved.add(trackToMediaItem(clicked))
                        api.getAlbumTracks(clicked.albumId)
                            .filter { it.id != clicked.id }
                            .forEach { resolved.add(trackToMediaItem(it)) }
                        expanded = true
                    } catch (_: Exception) {
                        resolved.clear()
                    }
                }
                if (!expanded) {
                    mediaItems.mapTo(resolved) { item ->
                        if (item.localConfiguration != null) {
                            item
                        } else if (item.mediaId.startsWith("track:")) {
                            val id = item.mediaId.removePrefix("track:").toLong()
                            item.buildUpon().setUri(api.streamUrl(id)).build()
                        } else {
                            item
                        }
                    }
                }
                future.set(resolved)
            }
            return future
        }
    }
}
