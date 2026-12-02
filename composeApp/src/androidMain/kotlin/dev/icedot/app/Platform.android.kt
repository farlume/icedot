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
import android.provider.OpenableColumns
import java.io.ByteArrayOutputStream

@Composable
actual fun PlatformBackHandler(enabled: Boolean, onBack: () -> Unit) {
    BackHandler(enabled, onBack)
}

@Composable
actual fun rememberOpenBrowser(): (String) -> Unit {
    val context = LocalContext.current
    return remember(context) {
        { url ->
            val uri = android.net.Uri.parse(url)
            val preferred = listOf(
                "com.android.chrome",
                "com.microsoft.emmx",
                "org.mozilla.firefox",
                "com.brave.browser",
            )
            var launched = false
            for (pkg in preferred) {
                val intent = android.content.Intent(android.content.Intent.ACTION_VIEW, uri)
                    .setPackage(pkg)
                    .addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)
                if (runCatching { context.startActivity(intent) }.isSuccess) {
                    launched = true
                    break
                }
            }
            if (!launched) {
                val fallback = android.content.Intent(android.content.Intent.ACTION_VIEW, uri)
                    .addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)
                runCatching { context.startActivity(fallback) }
            }
        }
    }
}

@Composable
actual fun rememberVoiceInput(onResult: (String) -> Unit, onError: (String) -> Unit): (() -> Unit)? {
    val resultCb = rememberUpdatedState(onResult)
    val errorCb = rememberUpdatedState(onError)
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
        if (res.resultCode == android.app.Activity.RESULT_OK) {
            val text = res.data
                ?.getStringArrayListExtra(android.speech.RecognizerIntent.EXTRA_RESULTS)
                ?.firstOrNull()
                ?.trim()
            if (!text.isNullOrEmpty()) {
                resultCb.value(text)
            }
        }
    }
    return remember(launcher) {
        {
            val intent = android.content.Intent(android.speech.RecognizerIntent.ACTION_RECOGNIZE_SPEECH).apply {
                putExtra(
                    android.speech.RecognizerIntent.EXTRA_LANGUAGE_MODEL,
                    android.speech.RecognizerIntent.LANGUAGE_MODEL_FREE_FORM,
                )
                putExtra(android.speech.RecognizerIntent.EXTRA_PROMPT, "请说出你的指令…")
            }
            runCatching { launcher.launch(intent) }.onFailure {
                errorCb.value("当前设备未安装系统语音识别服务")
            }
        }
    }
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
            override fun play(name: String, mime: String, bytes: ByteArray) {
                val file = cacheFile(context, name, bytes)
                context.startActivity(
                    android.content.Intent(context, VideoActivity::class.java)
                        .putExtra(VideoActivity.EXTRA_PATH, file.absolutePath)
                        .putExtra(VideoActivity.EXTRA_MIME, mime)
                        .addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK),
                )
            }

            override fun open(name: String, mime: String, bytes: ByteArray) {
                val file = cacheFile(context, name, bytes)
                val safe = file.name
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

internal fun cacheFile(context: android.content.Context, name: String, bytes: ByteArray): java.io.File {
    val dir = java.io.File(context.cacheDir, "shared").apply { mkdirs() }
    val safe = name.replace(Regex("[/\\\\:*?\"<>|]"), "_").ifBlank { "file" }
    return java.io.File(dir, safe).apply { writeBytes(bytes) }
}

@Composable
actual fun rememberFilePicker(onPicked: (PickedImage) -> Unit, onError: (String) -> Unit): () -> Unit {
    val context = LocalContext.current
    val picked = rememberUpdatedState(onPicked)
    val failed = rememberUpdatedState(onError)
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        val resolver = context.contentResolver
        var name = "file"
        var size = -1L
        resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { c ->
            if (c.moveToFirst()) {
                c.getString(0)?.let { name = it }
                if (!c.isNull(1)) size = c.getLong(1)
            }
        }
        if (size > MaxUploadBytes) {
            failed.value("文件不能超过 50MB")
            return@rememberLauncherForActivityResult
        }
        val bytes = runCatching { resolver.openInputStream(uri)?.use { it.readBytes() } }.getOrNull()
        when {
            bytes == null -> failed.value("读取文件失败")
            bytes.size > MaxUploadBytes -> failed.value("文件不能超过 50MB")
            else -> picked.value(PickedImage(bytes, name, resolver.getType(uri) ?: "application/octet-stream"))
        }
    }
    return { launcher.launch(arrayOf("*/*")) }
}

@Composable
actual fun rememberCopyToClipboard(): (String) -> Unit {
    val context = LocalContext.current
    return remember(context) {
        { text ->
            val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
            cm?.setPrimaryClip(android.content.ClipData.newPlainText("ice", text))
        }
    }
}
