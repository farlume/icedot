package dev.icedot.app

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.platform.LocalContext
import java.io.ByteArrayOutputStream

@Composable
actual fun PlatformBackHandler(enabled: Boolean, onBack: () -> Unit) {
    BackHandler(enabled, onBack)
}

@Composable
actual fun rememberImagePicker(onPicked: (PickedImage) -> Unit): () -> Unit {
    val context = LocalContext.current
    val callback = rememberUpdatedState(onPicked)
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        val resolver = context.contentResolver
        val mime = resolver.getType(uri) ?: "image/jpeg"
        val bytes = runCatching { resolver.openInputStream(uri)?.use { it.readBytes() } }.getOrNull() ?: return@rememberLauncherForActivityResult
        if (mime in SupportedImageMimes) {
            callback.value(PickedImage(bytes, "image." + mime.substringAfter('/'), mime))
        } else {
            // HEIC 等格式转成 JPEG 再上传
            val bitmap = BitmapFactory.decodeByteArray(bytes, 0, bytes.size) ?: return@rememberLauncherForActivityResult
            val out = ByteArrayOutputStream()
            bitmap.compress(Bitmap.CompressFormat.JPEG, 90, out)
            callback.value(PickedImage(out.toByteArray(), "image.jpg", "image/jpeg"))
        }
    }
    return { launcher.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }
}

@Composable
actual fun rememberFileActions(): FileActions {
    val context = LocalContext.current
    return remember(context) {
        object : FileActions {
            override fun open(name: String, mime: String, bytes: ByteArray) {
                val dir = java.io.File(context.cacheDir, "shared").apply { mkdirs() }
                val safe = name.replace(Regex("[/\\\\:*?\"<>|]"), "_").ifBlank { "file" }
                val file = java.io.File(dir, safe)
                file.writeBytes(bytes)
                val uri = androidx.core.content.FileProvider.getUriForFile(context, context.packageName + ".icedot.files", file)
                val type = mime.ifBlank { "application/octet-stream" }
                val view = android.content.Intent(android.content.Intent.ACTION_VIEW)
                    .setDataAndType(uri, type)
                    .addFlags(android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION or android.content.Intent.FLAG_ACTIVITY_NEW_TASK)
                try {
                    context.startActivity(view)
                } catch (_: android.content.ActivityNotFoundException) {
                    val send = android.content.Intent(android.content.Intent.ACTION_SEND)
                        .setType(type)
                        .putExtra(android.content.Intent.EXTRA_STREAM, uri)
                        .addFlags(android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    context.startActivity(
                        android.content.Intent.createChooser(send, safe).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK),
                    )
                }
            }
        }
    }
}
