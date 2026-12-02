package dev.icedot.app

import androidx.compose.runtime.Composable

class PickedImage(val bytes: ByteArray, val name: String, val mime: String)

/** 系统返回键（Android）；其它平台为空实现。 */
@Composable
expect fun PlatformBackHandler(enabled: Boolean, onBack: () -> Unit)

/** 返回一个打开系统图片选择器的函数；选中后回调（主线程）。 */
@Composable
expect fun rememberImagePicker(onPicked: (PickedImage) -> Unit): () -> Unit

/**
 * 返回一个打开系统文件选择器的函数（任意类型，PDF、Word、表格、压缩包…）。
 * 超过 [MaxUploadBytes] 的文件不读入内存，回调 onError。
 */
@Composable
expect fun rememberFilePicker(onPicked: (PickedImage) -> Unit, onError: (String) -> Unit): () -> Unit

/** 服务端对非图片上传的上限。 */
const val MaxUploadBytes = 50L * 1024 * 1024

internal val SupportedImageMimes = setOf("image/png", "image/jpeg", "image/webp", "image/gif")

/** 把下载好的文件交给系统打开/分享/保存。 */
interface FileActions {
    /** Show the file with the system viewer (or hand it to an app that can). */
    fun open(name: String, mime: String, bytes: ByteArray)

    /** Offer the file to other apps / save it. */
    fun share(name: String, mime: String, bytes: ByteArray) = open(name, mime, bytes)

    /** Play a video or audio file, in the app where the platform allows. */
    fun play(name: String, mime: String, bytes: ByteArray) = open(name, mime, bytes)
}

@Composable
expect fun rememberFileActions(): FileActions

/** 返回一个将纯文本写入系统剪贴板的函数（全平台无弃用告警实现）。 */
@Composable
expect fun rememberCopyToClipboard(): (String) -> Unit

/** 打开外部浏览器（Android 优先使用 Chrome / Edge / Firefox，避免国产老旧内置浏览器拦截 OAuth）。 */
@Composable
expect fun rememberOpenBrowser(): (String) -> Unit

/** 语音输入（系统语音转文字）；当前平台不支持时返回 null。 */
@Composable
expect fun rememberVoiceInput(onResult: (String) -> Unit, onError: (String) -> Unit): (() -> Unit)?
