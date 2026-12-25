package fr.borismallach.galaxie.data

import android.content.Context

class SessionStore(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences("galaxie_session", Context.MODE_PRIVATE)

    var serverUrl: String
        get() = prefs.getString("server_url", "")?.trimEnd('/') ?: ""
        set(value) = prefs.edit().putString("server_url", value.trim().trimEnd('/')).apply()

    var cookieHeader: String
        get() = prefs.getString("cookie_header", "") ?: ""
        set(value) = prefs.edit().putString("cookie_header", value).apply()

    var username: String
        get() = prefs.getString("username", "") ?: ""
        set(value) = prefs.edit().putString("username", value).apply()

    var theme: String
        get() = prefs.getString("theme", "bowiz") ?: "bowiz"
        set(value) = prefs.edit().putString("theme", value).apply()

    var streamQuality: String
        get() = prefs.getString("stream_quality", "original") ?: "original"
        set(value) = prefs.edit().putString("stream_quality", value).apply()

    var globeAutoRotate: Boolean
        get() = prefs.getBoolean("globe_auto_rotate", true)
        set(value) = prefs.edit().putBoolean("globe_auto_rotate", value).apply()

    var globeRotSpeed: Float
        get() = prefs.getFloat("globe_rot_speed", 1f)
        set(value) = prefs.edit().putFloat("globe_rot_speed", value).apply()

    fun isLoggedIn(): Boolean = serverUrl.isNotBlank() && cookieHeader.isNotBlank()

    fun clear() {
        prefs.edit().remove("cookie_header").remove("username").apply()
    }
}
