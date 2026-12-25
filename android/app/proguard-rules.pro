# Galaxie — règles R8/ProGuard (release)
#
# La minification est activée depuis la 1.4.1. Les bibliothèques embarquent
# leurs règles consumer (Media3, OkHttp, Coil, Compose) — ces règles ne font
# qu'ajouter les garde-fous manquants pour éviter tout crash release-only.

-keepattributes *Annotation*, InnerClasses, Signature, Exceptions, EnclosingMethod

# --- Kotlin coroutines ---
-dontwarn kotlinx.coroutines.**
-keepclassmembers class kotlinx.coroutines.** {
    volatile <fields>;
}

# --- OkHttp / Okio (compléments aux règles consumer) ---
-dontwarn okhttp3.internal.platform.**
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn org.openjsse.**
-dontwarn org.codehaus.mojo.animal_sniffer.**

# --- Guava (ListenableFuture utilisé par Media3 session) ---
-dontwarn com.google.errorprone.annotations.**
-dontwarn com.google.j2objc.annotations.**
-dontwarn javax.annotation.**
-dontwarn sun.misc.**

# --- Media3 : les classes référencées par le manifest (GalaxieMediaService,
#     MediaSessionService, MediaButtonReceiver) sont conservées automatiquement
#     par AGP. On garde aussi les constructeurs publics du package media.
-keep class fr.borismallach.galaxie.media.** {
    public <init>();
}

# --- org.json : parsing manuel, pas de réflexion — rien à conserver.
