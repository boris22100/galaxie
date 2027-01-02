package fr.borismallach.galaxie.data

import android.content.Context
import okhttp3.Call
import okhttp3.Callback
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.URLEncoder
import java.util.concurrent.TimeUnit

data class AlbumDto(
    val id: Long,
    val title: String,
    val artist: String,
    val year: Int?,
    val coverHash: String
)

data class TrackDto(
    val id: Long,
    val albumId: Long,
    val title: String,
    val artist: String,
    val album: String,
    val coverHash: String,
    val durationMs: Long,
    val format: String = "",
    val sampleRate: Int = 0,
    val bitDepth: Int = 0,
    val isFavorite: Boolean = false
)

/// Hi-Res : au moins 24 bits ou fréquence d'échantillonnage supérieure à 48 kHz
/// (mêmes critères que le badge de l'interface web).
fun TrackDto.isHiRes(): Boolean = bitDepth >= 24 || sampleRate > 48000

/// Spécifications audio à afficher, ex. « HI-RES · FLAC · 24-bit · 96 kHz ».
/// Renvoie null si aucune information n'est connue.
fun TrackDto.audioSpecs(): String? {
    val parts = mutableListOf<String>()
    if (isHiRes()) parts.add("HI-RES")
    if (format.isNotBlank()) parts.add(format.uppercase())
    if (bitDepth >= 16) parts.add("$bitDepth-bit")
    if (sampleRate > 0) {
        val khz = sampleRate / 1000.0
        parts.add("${if (khz == khz.toLong().toDouble()) khz.toLong().toString() else khz.toString()} kHz")
    }
    return if (parts.isEmpty()) null else parts.joinToString(" · ")
}

data class PlaylistDto(
    val id: Long,
    val name: String,
    val trackCount: Int,
    val coverHash: String = ""
)

data class ArtistDto(
    val id: Long,
    val name: String,
    val albumCount: Int,
    val imageHash: String
)

data class GenreDto(
    val name: String,
    val count: Int,
    val coverHash: String = ""
)

data class YearDto(
    val year: Int,
    val count: Int,
    val coverHash: String = ""
)

data class SmartPlaylistDto(
    val key: String,
    val name: String,
    val description: String
)

data class SearchResultDto(
    val albums: List<AlbumDto>,
    val tracks: List<TrackDto>
)

data class StatsDto(
    val totalTracks: Int,
    val totalAlbums: Int,
    val totalArtists: Int,
    val totalDurationMs: Long
)

class GalaxieApi(context: Context) {
    val store = SessionStore(context)

    private val artworkRefreshLock = Any()
    private var artworkRefreshInFlight = false

    val httpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .addInterceptor { chain ->
            val req = chain.request().newBuilder()
            val cookie = store.cookieHeader
            if (cookie.isNotBlank()) {
                req.header("Cookie", cookie)
            }
            if (chain.request().method != "GET" && store.serverUrl.isNotBlank()) {
                req.header("Origin", store.serverUrl)
            }
            chain.proceed(req.build())
        }
        .build()

    fun streamUrl(trackId: Long): String {
        val q = store.streamQuality
        return if (q == "original" || q.isBlank()) {
            "${store.serverUrl}/api/v1/stream/$trackId"
        } else {
            "${store.serverUrl}/api/v1/stream/$trackId?quality=$q"
        }
    }

    fun coverUrl(coverHash: String): String? {
        if (coverHash.isBlank()) return null
        val base = "${store.serverUrl}/api/v1/covers/$coverHash"
        val expiry = store.artworkExpiry
        val key = store.artworkKey
        // Marge d'une heure : on rafraîchit avant expiration. Android Auto télécharge les
        // pochettes avec son propre client HTTP, sans notre cookie de session — les URLs
        // doivent donc porter un jeton signé (covers uniquement, expirant côté serveur).
        return if (expiry > System.currentTimeMillis() / 1000 + 3600 && key.isNotBlank()) {
            "$base?e=$expiry&k=$key"
        } else {
            scheduleArtworkTokenRefresh()
            base
        }
    }

    /// Récupère GET /api/v1/auth/artwork-token de façon asynchrone et le stocke.
    /// Sans effet si non connecté ; au prochain appel de coverUrl les URLs seront signées.
    fun scheduleArtworkTokenRefresh() {
        if (store.serverUrl.isBlank() || store.cookieHeader.isBlank()) return
        synchronized(artworkRefreshLock) {
            if (artworkRefreshInFlight) return
            artworkRefreshInFlight = true
        }
        val req = Request.Builder()
            .url("${store.serverUrl}/api/v1/auth/artwork-token")
            .get()
            .build()
        httpClient.newCall(req).enqueue(object : Callback {
            override fun onResponse(call: Call, response: Response) {
                response.use { resp ->
                    if (resp.isSuccessful) {
                        runCatching {
                            val o = JSONObject(resp.body?.string() ?: "")
                            store.artworkExpiry = o.optLong("e", 0L)
                            store.artworkKey = o.optString("k", "")
                        }
                    }
                }
                synchronized(artworkRefreshLock) { artworkRefreshInFlight = false }
            }

            override fun onFailure(call: Call, e: IOException) {
                synchronized(artworkRefreshLock) { artworkRefreshInFlight = false }
            }
        })
    }

    fun login(baseUrl: String, username: String, password: String): Result<Unit> {
        return runCatching {
            val cleanUrl = baseUrl.trim().trimEnd('/')
            val body = JSONObject()
                .put("username", username)
                .put("password", password)
                .toString()
                .toRequestBody("application/json; charset=utf-8".toMediaType())

            val req = Request.Builder()
                .url("$cleanUrl/api/v1/auth/login")
                .post(body)
                .build()

            httpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) error("Connexion refusée (${resp.code})")
                val cookies = resp.headers("Set-Cookie").map { it.substringBefore(";") }
                if (cookies.isEmpty()) error("Aucun cookie de session reçu")
                store.serverUrl = cleanUrl
                store.cookieHeader = cookies.joinToString("; ")
                store.username = username
                // Pochettes signées dès la connexion (utile pour Android Auto)
                scheduleArtworkTokenRefresh()
            }
        }
    }

    private fun getRaw(path: String): String {
        val req = Request.Builder().url("${store.serverUrl}$path").get().build()
        httpClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) error("HTTP ${resp.code} sur $path")
            return resp.body?.string() ?: ""
        }
    }

    private fun postEmpty(path: String): String {
        val req = Request.Builder()
            .url("${store.serverUrl}$path")
            .post("".toRequestBody(null))
            .build()
        httpClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) error("HTTP ${resp.code} sur $path")
            return resp.body?.string() ?: ""
        }
    }

    fun getAlbums(): List<AlbumDto> = parseAlbums(JSONArray(getRaw("/api/v1/globe")))
    fun getAllTracks(): List<TrackDto> = parseTracks(getRaw("/api/v1/tracks"))
    fun getAlbumTracks(albumId: Long): List<TrackDto> = parseTracks(getRaw("/api/v1/albums/$albumId"))

    fun getTrack(id: Long): TrackDto {
        val o = JSONObject(getRaw("/api/v1/tracks/$id"))
        return parseTracksArray(JSONArray().put(o)).first()
    }
    fun getPlaylistTracks(playlistId: Long): List<TrackDto> = parseTracks(getRaw("/api/v1/playlists/$playlistId"))
    fun getFavorites(): List<TrackDto> = parseTracks(getRaw("/api/v1/favorites"))
    fun getRecent(): List<TrackDto> = parseTracks(getRaw("/api/v1/recent"))
    fun getRandomTracks(): List<TrackDto> = parseTracks(getRaw("/api/v1/tracks/random"))

    fun getArtists(): List<ArtistDto> {
        val arr = JSONArray(getRaw("/api/v1/artists"))
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            ArtistDto(
                id = o.optLong("id"),
                name = o.optString("name", "Artiste"),
                albumCount = o.optInt("album_count", 0),
                imageHash = o.optString("image_hash", "")
            )
        }
    }

    fun getArtistAlbums(artistId: Long): List<AlbumDto> =
        parseAlbums(JSONArray(getRaw("/api/v1/artists/$artistId/albums")))

    fun getGenres(): List<GenreDto> {
        val arr = JSONArray(getRaw("/api/v1/genres"))
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            GenreDto(
                name = o.optString("genre", o.optString("name", "")),
                count = o.optInt("count", o.optInt("album_count", 0)),
                coverHash = o.optString("cover_hash", "")
            )
        }
    }

    fun getGenreAlbums(genre: String): List<AlbumDto> {
        val enc = URLEncoder.encode(genre, "UTF-8").replace("+", "%20")
        return parseAlbums(JSONArray(getRaw("/api/v1/genres/$enc/albums")))
    }

    fun getYears(): List<YearDto> {
        // L'API renvoie { "years": [...], "decades": [...] } — on parse l'objet, pas un tableau direct.
        val obj = JSONObject(getRaw("/api/v1/years"))
        val arr = obj.optJSONArray("years") ?: JSONArray()
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            YearDto(
                year = o.optInt("year", 0),
                count = o.optInt("album_count", o.optInt("count", 0)),
                coverHash = o.optString("cover_hash", "")
            )
        }
    }

    fun getYearAlbums(year: Int): List<AlbumDto> =
        parseAlbums(JSONArray(getRaw("/api/v1/years/$year/albums")))

    fun getPlaylists(): List<PlaylistDto> {
        val arr = JSONArray(getRaw("/api/v1/playlists"))
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            PlaylistDto(
                id = o.optLong("id"),
                name = o.optString("name", "Playlist"),
                trackCount = o.optInt("track_count", 0),
                coverHash = o.optString("cover_hash", "")
            )
        }
    }

    fun getSmartPlaylists(): List<SmartPlaylistDto> {
        val arr = JSONArray(getRaw("/api/v1/smart-playlists"))
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            SmartPlaylistDto(
                key = o.optString("key", ""),
                name = o.optString("name", ""),
                description = o.optString("description", "")
            )
        }
    }

    fun getSmartPlaylistTracks(key: String): List<TrackDto> {
        val enc = URLEncoder.encode(key, "UTF-8")
        return parseTracks(getRaw("/api/v1/smart-playlists/$enc"))
    }

    fun search(query: String): SearchResultDto {
        val enc = URLEncoder.encode(query, "UTF-8")
        val o = JSONObject(getRaw("/api/v1/search?q=$enc"))
        val albums = parseAlbums(o.optJSONArray("albums") ?: JSONArray())
        val tracks = parseTracksArray(o.optJSONArray("tracks") ?: JSONArray())
        return SearchResultDto(albums, tracks)
    }

    fun getStats(): StatsDto {
        val o = JSONObject(getRaw("/api/v1/stats"))
        return StatsDto(
            totalTracks = o.optInt("tracks", o.optInt("total_tracks", 0)),
            totalAlbums = o.optInt("albums", o.optInt("total_albums", 0)),
            totalArtists = o.optInt("artists", o.optInt("total_artists", 0)),
            totalDurationMs = o.optLong("total_duration_ms", 0L)
        )
    }

    fun toggleFavorite(trackId: Long) {
        postEmpty("/api/v1/tracks/$trackId/favorite")
    }

    fun markPlayed(trackId: Long) {
        runCatching { postEmpty("/api/v1/tracks/$trackId/play") }
    }

    fun triggerScan(): Result<Unit> = runCatching {
        postEmpty("/api/v1/admin/scan")
    }

    private fun parseAlbums(arr: JSONArray): List<AlbumDto> = List(arr.length()) { i ->
        val o = arr.getJSONObject(i)
        AlbumDto(
            id = o.optLong("id"),
            title = o.optString("title", "Album"),
            artist = o.optString("artist", ""),
            year = if (o.has("year") && !o.isNull("year")) o.optInt("year") else null,
            coverHash = o.optString("cover_hash", "")
        )
    }

    private fun parseTracks(raw: String): List<TrackDto> {
        val trimmed = raw.trim()
        val arr = if (trimmed.startsWith("[")) {
            JSONArray(trimmed)
        } else {
            JSONObject(trimmed).optJSONArray("tracks") ?: JSONArray()
        }
        return parseTracksArray(arr)
    }

    private fun parseTracksArray(arr: JSONArray): List<TrackDto> = List(arr.length()) { i ->
        val o = arr.getJSONObject(i)
        TrackDto(
            id = o.optLong("id"),
            albumId = o.optLong("album_id"),
            title = o.optString("title", "Titre"),
            artist = o.optString("artist", ""),
            album = o.optString("album", ""),
            coverHash = o.optString("cover_hash", ""),
            durationMs = o.optLong("duration_ms", 0L),
            format = o.optString("format", ""),
            sampleRate = o.optInt("sample_rate", 0),
            bitDepth = o.optInt("bit_depth", 0),
            isFavorite = o.optBoolean("is_favorite", false)
        )
    }
}
