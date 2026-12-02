package dev.icedot.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import java.awt.FileDialog
import java.awt.Frame
import java.io.File

@Composable
actual fun PlatformBackHandler(enabled: Boolean, onBack: () -> Unit) = Unit

@Composable
actual fun rememberOpenBrowser(): (String) -> Unit {
    val uriHandler = androidx.compose.ui.platform.LocalUriHandler.current
    return remember(uriHandler) { { url -> runCatching { uriHandler.openUri(url) } } }
}

@Composable
actual fun rememberVoiceInput(onResult: (String) -> Unit, onError: (String) -> Unit): (() -> Unit)? = null

private val extensionMimes = mapOf(
    "png" to "image/png",
    "jpg" to "image/jpeg",
    "jpeg" to "image/jpeg",
    "webp" to "image/webp",
    "gif" to "image/gif",
)

@Composable
actual fun rememberImagePicker(onPicked: (PickedImage) -> Unit): () -> Unit {
    val callback = rememberUpdatedState(onPicked)
    return remember {
        {
            val dialog = FileDialog(null as Frame?, "选择图片", FileDialog.LOAD).apply {
                setFilenameFilter { _, name -> name.substringAfterLast('.').lowercase() in extensionMimes }
                isVisible = true
            }
            val name = dialog.file
            val dir = dialog.directory
            if (name != null && dir != null) {
                val mime = extensionMimes[name.substringAfterLast('.').lowercase()]
                if (mime != null) {
                    val bytes = File(dir, name).readBytes()
                    callback.value(PickedImage(bytes, name, mime))
                }
            }
        }
    }
}

@Composable
actual fun rememberFileActions(): FileActions = remember {
    object : FileActions {
        override fun open(name: String, mime: String, bytes: ByteArray) {
            val dialog = FileDialog(null as Frame?, "保存文件", FileDialog.SAVE).apply {
                file = name
                isVisible = true
            }
            val target = dialog.file ?: return
            val file = File(dialog.directory, target)
            file.writeBytes(bytes)
            if (java.awt.Desktop.isDesktopSupported()) {
                val desktop = java.awt.Desktop.getDesktop()
                if (desktop.isSupported(java.awt.Desktop.Action.OPEN)) runCatching { desktop.open(file) }
            }
        }
    }
}

@Composable
actual fun rememberFilePicker(onPicked: (PickedImage) -> Unit, onError: (String) -> Unit): () -> Unit {
    val picked = rememberUpdatedState(onPicked)
    val failed = rememberUpdatedState(onError)
    return remember {
        {
            val dialog = FileDialog(null as Frame?, "选择文件", FileDialog.LOAD).apply { isVisible = true }
            val name = dialog.file
            val dir = dialog.directory
            if (name != null && dir != null) {
                val f = File(dir, name)
                if (f.length() > MaxUploadBytes) {
                    failed.value("文件不能超过 50MB")
                } else {
                    picked.value(PickedImage(f.readBytes(), name, extensionMimes[name.substringAfterLast('.').lowercase()] ?: "application/octet-stream"))
                }
            }
        }
    }
}

@Composable
actual fun rememberCopyToClipboard(): (String) -> Unit = remember {
    { text ->
        runCatching {
            val sel = java.awt.datatransfer.StringSelection(text)
            java.awt.Toolkit.getDefaultToolkit().systemClipboard.setContents(sel, sel)
        }
    }
}
