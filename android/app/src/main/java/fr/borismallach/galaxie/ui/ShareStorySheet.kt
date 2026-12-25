package fr.borismallach.galaxie.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.*
import android.graphics.drawable.BitmapDrawable
import android.net.Uri
import android.widget.Toast
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
import coil.ImageLoader
import fr.borismallach.galaxie.R
import coil.request.ImageRequest
import coil.request.SuccessResult
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileOutputStream

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ShareStorySheet(
    title: String,
    artist: String,
    artUri: Uri?,
    imageLoader: ImageLoader,
    palette: GalaxiePalette,
    onDismiss: () -> Unit
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var busy by remember { mutableStateOf(false) }

    fun shareTo(mode: String) {
        if (busy) return
        busy = true
        scope.launch {
            val uri = withContext(Dispatchers.IO) {
                generateStoryCardUri(context, imageLoader, title, artist, artUri)
            }
            busy = false
            if (uri == null) {
                Toast.makeText(context, "Impossible de générer la carte", Toast.LENGTH_SHORT).show()
                return@launch
            }
            when (mode) {
                "instagram" -> {
                    val intent = Intent("com.instagram.share.ADD_TO_STORY").apply {
                        setDataAndType(uri, "image/png")
                        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        putExtra("content_url", "https://galaxie.mallach.fr")
                    }
                    context.grantUriPermission("com.instagram.android", uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    runCatching { context.startActivity(intent) }.onFailure {
                        Toast.makeText(context, "Instagram n'est pas installé", Toast.LENGTH_SHORT).show()
                    }
                }
                "facebook" -> {
                    val intent = Intent("com.facebook.stories.ADD_TO_STORY").apply {
                        setDataAndType(uri, "image/png")
                        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    }
                    context.grantUriPermission("com.facebook.katana", uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    runCatching { context.startActivity(intent) }.onFailure {
                        Toast.makeText(context, "Facebook n'est pas installé", Toast.LENGTH_SHORT).show()
                    }
                }
                else -> {
                    val intent = Intent(Intent.ACTION_SEND).apply {
                        type = "image/png"
                        putExtra(Intent.EXTRA_STREAM, uri)
                        putExtra(Intent.EXTRA_TEXT, "$title — $artist (via Galaxie)")
                        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    }
                    context.startActivity(Intent.createChooser(intent, "Partager la carte"))
                }
            }
            onDismiss()
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = palette.bg,
        dragHandle = { BottomSheetDefaults.DragHandle(color = palette.muted) }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Surface(
                color = palette.surface,
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, palette.border),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.padding(14.dp)) {
                    Text("Partager avec quelqu'un", style = MaterialTheme.typography.titleMedium, color = palette.fg)
                    Spacer(Modifier.height(4.dp))
                    Text(
                        "$title — ${artist.ifBlank { "Galaxie" }}",
                        style = MaterialTheme.typography.bodySmall,
                        color = palette.muted
                    )
                }
            }

            if (busy) {
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth(), color = palette.accent)
            }

            ShareActionRow(Icons.Default.PhotoCamera, "Instagram Stories", palette) { shareTo("instagram") }
            ShareActionRow(Icons.Default.Public, "Facebook Stories", palette) { shareTo("facebook") }
            ShareActionRow(Icons.Default.ContentCopy, "Copier le titre", palette) {
                val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                cm.setPrimaryClip(ClipData.newPlainText("Galaxie", "$title — $artist"))
                Toast.makeText(context, "Copié dans le presse-papiers", Toast.LENGTH_SHORT).show()
                onDismiss()
            }
            ShareActionRow(Icons.Default.Share, "Plus (image PNG)", palette) { shareTo("more") }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun ShareActionRow(
    icon: ImageVector,
    label: String,
    palette: GalaxiePalette,
    onClick: () -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(vertical = 10.dp, horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Icon(icon, null, tint = palette.accent, modifier = Modifier.size(24.dp))
        Spacer(Modifier.width(16.dp))
        Text(label, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium, color = palette.fg)
    }
}

private suspend fun generateStoryCardUri(
    context: Context,
    imageLoader: ImageLoader,
    title: String,
    artist: String,
    artUri: Uri?
): Uri? {
    val coverBmp: Bitmap? = if (artUri != null) {
        runCatching {
            val req = ImageRequest.Builder(context).data(artUri).allowHardware(false).size(900).build()
            val res = imageLoader.execute(req)
            ((res as? SuccessResult)?.drawable as? BitmapDrawable)?.bitmap
        }.getOrNull()
    } else null

    val w = 1080
    val h = 1920
    val out = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
    val canvas = Canvas(out)

    // 1. Fond flouté issu de la pochette (downscale -> upscale fluide)
    if (coverBmp != null) {
        val tiny = Bitmap.createScaledBitmap(coverBmp, 24, 24, true)
        val bgPaint = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
        canvas.drawBitmap(tiny, null, Rect(0, 0, w, h), bgPaint)
        tiny.recycle()
        canvas.drawColor(Color.argb(145, 8, 20, 24))
    } else {
        canvas.drawColor(Color.rgb(10, 32, 38))
    }

    // 2. Badge centré (logo + GALAXIE) au-dessus de la carte
    val badgePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.WHITE
        textSize = 44f
        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
        letterSpacing = 0.22f
    }
    val badgeText = "GALAXIE"
    val badgeTextWidth = badgePaint.measureText(badgeText)
    val badgeLogoSize = 56f
    val badgeGap = 18f
    val badgeStartX = (w - badgeLogoSize - badgeGap - badgeTextWidth) / 2f
    val badgeBaseline = 430f
    ContextCompat.getDrawable(context, R.drawable.ic_galaxie_logo)?.let { logo ->
        val logoRect = RectF(
            badgeStartX,
            badgeBaseline - 46f,
            badgeStartX + badgeLogoSize,
            badgeBaseline + 10f
        )
        val save = canvas.save()
        canvas.clipPath(Path().apply {
            addRoundRect(logoRect, 12f, 12f, Path.Direction.CW)
        })
        logo.setBounds(
            logoRect.left.toInt(),
            logoRect.top.toInt(),
            logoRect.right.toInt(),
            logoRect.bottom.toInt()
        )
        logo.draw(canvas)
        canvas.restoreToCount(save)
    }
    canvas.drawText(badgeText, badgeStartX + badgeLogoSize + badgeGap, badgeBaseline, badgePaint)

    // 3. Carte centrale blanche arrondie façon Tidal
    val cardRect = RectF(120f, 470f, 960f, 1520f)
    val cardPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE }
    canvas.drawRoundRect(cardRect, 28f, 28f, cardPaint)

    // 4. Pochette nette centrée dans la carte
    val artRect = RectF(156f, 506f, 924f, 1274f)
    if (coverBmp != null) {
        val save = canvas.save()
        val clip = Path().apply { addRoundRect(artRect, 18f, 18f, Path.Direction.CW) }
        canvas.clipPath(clip)
        canvas.drawBitmap(coverBmp, null, artRect, Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG))
        canvas.restoreToCount(save)
    } else {
        canvas.drawRoundRect(artRect, 18f, 18f, Paint().apply { color = Color.rgb(20, 45, 52) })
    }

    // 5. Titre + Artiste centrés sous la pochette
    val titlePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.rgb(18, 22, 26)
        textSize = 48f
        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
        textAlign = Paint.Align.CENTER
    }
    val artistPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.rgb(90, 98, 106)
        textSize = 36f
        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
        textAlign = Paint.Align.CENTER
    }
    val safeTitle = if (title.length > 28) title.take(27) + "…" else title
    val safeArtist = if (artist.isBlank()) "Galaxie" else "Titre par $artist"
    canvas.drawText(safeTitle, w / 2f, 1375f, titlePaint)
    canvas.drawText(if (safeArtist.length > 36) safeArtist.take(35) + "…" else safeArtist, w / 2f, 1445f, artistPaint)

    val dir = File(context.cacheDir, "shared_cards").apply { mkdirs() }
    val file = File(dir, "galaxie-story.png")
    FileOutputStream(file).use { fos -> out.compress(Bitmap.CompressFormat.PNG, 95, fos) }
    out.recycle()

    return FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
}
