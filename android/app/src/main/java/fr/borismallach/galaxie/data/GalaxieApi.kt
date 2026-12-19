package fr.borismallach.galaxie.data

import android.content.Context
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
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
    val durationMs: Long
)

data class PlaylistDto(
    val id: Long,
    val name: String,
    val trackCount: Int
)

class GalaxieApi(context: Context) {
    val store = SessionStore(context)

    val httpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .addInterceptor { chain ->
            val req = chain.request().newBuilder()
            val cookie = store.cookieHeader
            if (cookie.isNotBlank()) {
                req.header("Cookie", cookie)
            }
            chain.proceed(req.build())
        }
        .build()

    fun streamUrl(trackId: Long): String = "${store.serverUrl}/api/v1/stream/$trackId"

    fun coverUrl(coverHash: String): String? =
        if (coverHash.isNotBlank()) "${store.serverUrl}/api/v1/covers/$coverHash" else null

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
                if (!resp.isSuccessful) {
                    error("Connexion refusée (${resp.code})")
                }
                val cookies = resp.headers("Set-Cookie").map { it.substringBefore(";") }
                if (cookies.isEmpty()) {
                    error("Aucun cookie de session reçu")
                }
                store.serverUrl = cleanUrl
                store.cookieHeader = cookies.joinToString("; ")
                store.username = username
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

    fun getAlbums(): List<AlbumDto> {
        val arr = JSONArray(getRaw("/api/v1/globe"))
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            AlbumDto(
                id = o.optLong("id"),
                title = o.optString("title", "Album"),
                artist = o.optString("artist", ""),
                year = if (o.has("year") && !o.isNull("year")) o.optInt("year") else null,
                coverHash = o.optString("cover_hash", "")
            )
        }
    }

    fun getPlaylists(): List<PlaylistDto> {
        val arr = JSONArray(getRaw("/api/v1/playlists"))
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            PlaylistDto(
                id = o.optLong("id"),
                name = o.optString("name", "Playlist"),
                trackCount = o.optInt("track_count", 0)
            )
        }
    }

    fun getAlbumTracks(albumId: Long): List<TrackDto> = parseTracks(getRaw("/api/v1/albums/$albumId"))
    fun getPlaylistTracks(playlistId: Long): List<TrackDto> = parseTracks(getRaw("/api/v1/playlists/$playlistId"))
    fun getFavorites(): List<TrackDto> = parseTracks(getRaw("/api/v1/favorites"))
    fun getRecent(): List<TrackDto> = parseTracks(getRaw("/api/v1/recent"))
    fun getRandomTracks(): List<TrackDto> = parseTracks(getRaw("/api/v1/tracks/random"))

    private fun parseTracks(raw: String): List<TrackDto> {
        val trimmed = raw.trim()
        val arr = if (trimmed.startsWith("[")) {
            JSONArray(trimmed)
        } else {
            JSONObject(trimmed).optJSONArray("tracks") ?: JSONArray()
        }
        return List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            TrackDto(
                id = o.optLong("id"),
                albumId = o.optLong("album_id"),
                title = o.optString("title", "Titre"),
                artist = o.optString("artist", ""),
                album = o.optString("album", ""),
                coverHash = o.optString("cover_hash", ""),
                durationMs = o.optLong("duration_ms", 0L)
            )
        }
    }
}
