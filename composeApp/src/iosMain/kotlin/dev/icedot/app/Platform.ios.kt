package dev.icedot.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import kotlinx.cinterop.ExperimentalForeignApi
import kotlinx.cinterop.addressOf
import kotlinx.cinterop.usePinned
import platform.Foundation.NSData
import platform.Foundation.create
import platform.Foundation.writeToFile
import platform.QuickLook.QLPreviewController
import platform.QuickLook.QLPreviewControllerDataSourceProtocol
import platform.QuickLook.QLPreviewItemProtocol
import platform.UIKit.popoverPresentationController
import platform.PhotosUI.PHPickerConfiguration
import platform.PhotosUI.PHPickerFilter
import platform.PhotosUI.PHPickerResult
import platform.PhotosUI.PHPickerViewController
import platform.PhotosUI.PHPickerViewControllerDelegateProtocol
import platform.UIKit.UIApplication
import platform.UIKit.UIImage
import platform.UIKit.UIImageJPEGRepresentation
import platform.UIKit.UIViewController
import platform.Foundation.NSURL
import platform.UIKit.UIDocumentPickerDelegateProtocol
import platform.UIKit.UIDocumentPickerViewController
import platform.UniformTypeIdentifiers.UTTypeItem
import platform.darwin.NSObject
import platform.darwin.dispatch_async
import platform.darwin.dispatch_get_main_queue
import platform.posix.memcpy

@Composable
actual fun PlatformBackHandler(enabled: Boolean, onBack: () -> Unit) = Unit

@Composable
actual fun rememberOpenBrowser(): (String) -> Unit {
    val uriHandler = androidx.compose.ui.platform.LocalUriHandler.current
    return remember(uriHandler) { { url -> runCatching { uriHandler.openUri(url) } } }
}

@Composable
actual fun rememberVoiceInput(onResult: (String) -> Unit, onError: (String) -> Unit): (() -> Unit)? = null

@OptIn(ExperimentalForeignApi::class)
private fun NSData.toByteArray(): ByteArray {
    val size = length.toInt()
    val out = ByteArray(size)
    if (size > 0) out.usePinned { memcpy(it.addressOf(0), bytes, length) }
    return out
}

private fun topViewController(): UIViewController? {
    var vc = UIApplication.sharedApplication.keyWindow?.rootViewController
    while (vc?.presentedViewController != null) vc = vc.presentedViewController
    return vc
}

private class PickerDelegate(private val onPicked: (PickedImage) -> Unit) : NSObject(), PHPickerViewControllerDelegateProtocol {
    override fun picker(picker: PHPickerViewController, didFinishPicking: List<*>) {
        picker.dismissViewControllerAnimated(true, null)
        val result = didFinishPicking.firstOrNull() as? PHPickerResult ?: return
        result.itemProvider.loadDataRepresentationForTypeIdentifier("public.image") { data, _ ->
            val image = data?.let { UIImage.imageWithData(it) } ?: return@loadDataRepresentationForTypeIdentifier
            // 统一转 JPEG（HEIC 等服务端不支持）
            val jpeg = UIImageJPEGRepresentation(image, 0.9) ?: return@loadDataRepresentationForTypeIdentifier
            val bytes = jpeg.toByteArray()
            dispatch_async(dispatch_get_main_queue()) { onPicked(PickedImage(bytes, "image.jpg", "image/jpeg")) }
        }
    }
}

@Composable
actual fun rememberImagePicker(onPicked: (PickedImage) -> Unit): () -> Unit {
    val callback = rememberUpdatedState(onPicked)
    // 代理在 PHPicker 中是弱引用，必须由 Compose 持有。
    val delegate = remember { PickerDelegate { callback.value(it) } }
    return remember {
        {
            val config = PHPickerConfiguration().apply {
                filter = PHPickerFilter.imagesFilter
                selectionLimit = 1
            }
            val picker = PHPickerViewController(configuration = config)
            picker.delegate = delegate
            topViewController()?.presentViewController(picker, animated = true, completion = null)
        }
    }
}

@OptIn(ExperimentalForeignApi::class, kotlinx.cinterop.BetaInteropApi::class)
private fun ByteArray.toNSData(): NSData = if (isEmpty()) NSData() else usePinned {
    NSData.create(bytes = it.addressOf(0), length = size.toULong())
}

@Composable
actual fun rememberFileActions(): FileActions = remember {
    object : FileActions {
        override fun open(name: String, mime: String, bytes: ByteArray) {
            val url = tempFile(name, bytes)
            val vc = topViewController() ?: return
            // QuickLook previews PDF, Office documents, images and text, and has its own
            // share button; for anything it can't render it still shows the file and offers sharing.
            val source = PreviewSource(PreviewItem(url, name))
            currentPreview = source // the data source is held weakly
            val ql = QLPreviewController()
            ql.dataSource = source
            vc.presentViewController(ql, animated = true, completion = null)
        }

        override fun share(name: String, mime: String, bytes: ByteArray) {
            val url = tempFile(name, bytes)
            val vc = topViewController() ?: return
            val share = platform.UIKit.UIActivityViewController(activityItems = listOf(url), applicationActivities = null)
            // iPad 需要锚点
            share.popoverPresentationController?.sourceView = vc.view
            vc.presentViewController(share, animated = true, completion = null)
        }
    }
}

private fun tempFile(name: String, bytes: ByteArray): platform.Foundation.NSURL {
    val safe = name.replace(Regex("[/\\\\:]"), "_").ifBlank { "file" }
    val path = platform.Foundation.NSTemporaryDirectory() + safe
    bytes.toNSData().writeToFile(path, atomically = true)
    return platform.Foundation.NSURL.fileURLWithPath(path)
}

private var currentPreview: PreviewSource? = null

// NSURL conforms to QLPreviewItem only through an Objective-C category, which
// Kotlin/Native casts don't see, so wrap it in an explicit implementation.
private class PreviewItem(private val url: platform.Foundation.NSURL, private val title: String) :
    platform.darwin.NSObject(), QLPreviewItemProtocol {
    override fun previewItemURL(): platform.Foundation.NSURL = url
    override fun previewItemTitle(): String = title
}

private class PreviewSource(private val item: PreviewItem) : platform.darwin.NSObject(), QLPreviewControllerDataSourceProtocol {
    override fun numberOfPreviewItemsInPreviewController(controller: QLPreviewController): Long = 1
    override fun previewController(controller: QLPreviewController, previewItemAtIndex: Long): QLPreviewItemProtocol = item
}

private class DocumentDelegate(
    private val onPicked: (PickedImage) -> Unit,
    private val onError: (String) -> Unit,
) : NSObject(), UIDocumentPickerDelegateProtocol {
    @OptIn(kotlinx.cinterop.BetaInteropApi::class)
    override fun documentPicker(controller: UIDocumentPickerViewController, didPickDocumentsAtURLs: List<*>) {
        val url = didPickDocumentsAtURLs.firstOrNull() as? NSURL ?: return
        val scoped = url.startAccessingSecurityScopedResource()
        try {
            val data = NSData.create(contentsOfURL = url)
            when {
                data == null -> onError("读取文件失败")
                data.length.toLong() > MaxUploadBytes -> onError("文件不能超过 50MB")
                else -> onPicked(PickedImage(data.toByteArray(), url.lastPathComponent ?: "file", "application/octet-stream"))
            }
        } finally {
            if (scoped) url.stopAccessingSecurityScopedResource()
        }
    }
}

@Composable
actual fun rememberFilePicker(onPicked: (PickedImage) -> Unit, onError: (String) -> Unit): () -> Unit {
    val picked = rememberUpdatedState(onPicked)
    val failed = rememberUpdatedState(onError)
    // The picker holds its delegate weakly.
    val delegate = remember { DocumentDelegate({ picked.value(it) }, { failed.value(it) }) }
    return remember {
        {
            val picker = UIDocumentPickerViewController(forOpeningContentTypes = listOf(UTTypeItem), asCopy = true)
            picker.delegate = delegate
            topViewController()?.presentViewController(picker, animated = true, completion = null)
        }
    }
}

@Composable
actual fun rememberCopyToClipboard(): (String) -> Unit = remember {
    { text ->
        platform.UIKit.UIPasteboard.generalPasteboard.string = text
    }
}
