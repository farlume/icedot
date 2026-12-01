package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.FolderZip
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.MusicNote
import androidx.compose.material.icons.outlined.IosShare
import androidx.compose.material.icons.outlined.PictureAsPdf
import androidx.compose.material.icons.outlined.Slideshow
import androidx.compose.material.icons.automirrored.outlined.Article
import androidx.compose.material.icons.outlined.TableChart
import androidx.compose.material.icons.automirrored.outlined.InsertDriveFile
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import dev.icedot.shared.ApiException
import dev.icedot.shared.Attachment
import dev.icedot.shared.formatBytes
import dev.icedot.shared.userMessage
import kotlinx.coroutines.launch

/** 渲染一组附件：图片叠放卡片 + 文件卡片列表。 */
@Composable
fun AttachmentsView(app: AppController, attachments: List<Attachment>, alignEnd: Boolean = false) {
    if (attachments.isEmpty()) return
    val images = attachments.filter { it.isImage }
    val media = attachments.filter { it.isPlayable }
    val files = attachments.filterNot { it.isImage || it.isPlayable }
    Column(
        Modifier.fillMaxWidth().padding(top = 6.dp),
        horizontalAlignment = if (alignEnd) Alignment.End else Alignment.Start,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (images.isNotEmpty()) ImageStack(app.api, images)
        media.forEach { MediaCard(app, it) }
        files.forEach { FileCard(app, it) }
    }
}

private fun iconFor(a: Attachment): ImageVector = when {
    a.mime == "application/pdf" || a.extension == "pdf" -> Icons.Outlined.PictureAsPdf
    a.mime.startsWith("video/") -> Icons.Outlined.Movie
    a.mime.startsWith("audio/") -> Icons.Outlined.MusicNote
    a.extension in setOf("pptx", "ppt", "key") || a.mime.contains("presentation") -> Icons.Outlined.Slideshow
    a.extension in setOf("docx", "doc") || a.mime.contains("wordprocessing") -> Icons.AutoMirrored.Outlined.Article
    a.mime.contains("zip") || a.extension in setOf("zip", "gz", "tar", "7z") -> Icons.Outlined.FolderZip
    a.mime == "text/csv" || a.extension in setOf("csv", "tsv", "xlsx", "xls") -> Icons.Outlined.TableChart
    a.extension in setOf("md", "markdown", "txt", "log") -> Icons.Outlined.Description
    a.isTextLike -> Icons.Outlined.Code
    else -> Icons.AutoMirrored.Outlined.InsertDriveFile
}

private val Attachment.isPlayable: Boolean get() = mime.startsWith("video/") || mime.startsWith("audio/")

/** 视频/音频：深色卡片 + 播放按钮，点击后下载并在应用内播放（桌面端交给系统播放器）。 */
@Composable
fun MediaCard(app: AppController, attachment: Attachment) {
    val scope = rememberCoroutineScope()
    val actions = rememberFileActions()
    var busy by remember { mutableStateOf(false) }
    val video = attachment.mime.startsWith("video/")
    val shape = RoundedCornerShape(18.dp)
    Box(
        Modifier
            .widthIn(max = 300.dp)
            .fillMaxWidth()
            .aspectRatio(if (video) 16f / 9f else 3.2f)
            .clip(shape)
            .background(Color(0xFF16161A))
            .clickable(enabled = !busy) {
                busy = true
                scope.launch {
                    try {
                        actions.play(attachment.displayName, attachment.mime, app.api.download(attachment))
                    } catch (e: ApiException) {
                        app.report(e)
                    } catch (e: Exception) {
                        app.toast = "无法播放：${e.message ?: "未知错误"}"
                    } finally {
                        busy = false
                    }
                }
            },
    ) {
        Box(
            Modifier.align(Alignment.Center).size(52.dp).clip(CircleShape).background(Color.White.copy(alpha = 0.18f)),
            contentAlignment = Alignment.Center,
        ) {
            if (busy) {
                CircularProgressIndicator(Modifier.size(22.dp), color = Color.White, strokeWidth = 2.dp)
            } else {
                Icon(Icons.Filled.PlayArrow, "播放", tint = Color.White, modifier = Modifier.size(30.dp))
            }
        }
        Row(Modifier.align(Alignment.BottomStart).fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Icon(if (video) Icons.Outlined.Movie else Icons.Outlined.MusicNote, null, tint = Color.White.copy(alpha = 0.8f), modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(6.dp))
            Text(
                attachment.displayName, color = Color.White, fontSize = 13.sp, maxLines = 1,
                overflow = TextOverflow.MiddleEllipsis, modifier = Modifier.weight(1f, fill = false),
            )
            if (attachment.size > 0) {
                Spacer(Modifier.width(8.dp))
                Text(formatBytes(attachment.size), color = Color.White.copy(alpha = 0.6f), fontSize = 12.sp)
            }
        }
    }
}

@Composable
fun FileCard(app: AppController, attachment: Attachment) {
    val scope = rememberCoroutineScope()
    val actions = rememberFileActions()
    var busy by remember { mutableStateOf(false) }
    var preview by remember { mutableStateOf(false) }
    val shape = RoundedCornerShape(18.dp)

    fun openExternally() {
        if (busy) return
        busy = true
        scope.launch {
            try {
                val bytes = app.api.download(attachment)
                actions.open(attachment.displayName, attachment.mime, bytes)
            } catch (e: ApiException) {
                app.report(e)
            } catch (e: Exception) {
                app.toast = "无法打开文件：${e.message ?: "未知错误"}"
            } finally {
                busy = false
            }
        }
    }

    Row(
        Modifier
            .widthIn(max = 320.dp)
            .clip(shape)
            .background(Palette.Surface)
            .border(1.dp, Color(0xFFE6E6E8), shape)
            .clickable { if (attachment.isTextLike) preview = true else openExternally() }
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(42.dp).clip(RoundedCornerShape(12.dp)).background(Palette.Chip), contentAlignment = Alignment.Center) {
            if (busy) {
                CircularProgressIndicator(Modifier.size(18.dp), color = Palette.Muted, strokeWidth = 2.dp)
            } else {
                Icon(iconFor(attachment), null, tint = Palette.Ink, modifier = Modifier.size(22.dp))
            }
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f, fill = false)) {
            Text(attachment.displayName, fontSize = 15.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.MiddleEllipsis)
            val meta = listOfNotNull(
                attachment.extension.uppercase().takeIf { it.isNotEmpty() },
                attachment.size.takeIf { it > 0 }?.let { formatBytes(it) },
            ).joinToString(" · ")
            if (meta.isNotEmpty()) Text(meta, fontSize = 12.sp, color = Palette.Muted)
        }
    }

    if (preview) {
        TextPreviewDialog(app, attachment, onShare = { bytes ->
            actions.share(attachment.displayName, attachment.mime, bytes)
        }) { preview = false }
    }
}

/** 文本类文件的应用内预览（等宽、可滚动、可选择），右上角可分享/保存。 */
@Composable
private fun TextPreviewDialog(app: AppController, attachment: Attachment, onShare: (ByteArray) -> Unit, onDismiss: () -> Unit) {
    var bytes by remember { mutableStateOf<ByteArray?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(attachment.id) {
        try {
            bytes = app.api.download(attachment)
        } catch (e: ApiException) {
            error = e.userMessage()
        }
    }
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(Modifier.fillMaxSize().background(Palette.Background).safeDrawingPadding()) {
            Row(Modifier.fillMaxWidth().padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 46.dp, onClick = onDismiss)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(attachment.displayName, fontSize = 17.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.MiddleEllipsis)
                    if (attachment.size > 0) Text(formatBytes(attachment.size), fontSize = 12.sp, color = Palette.Muted)
                }
                Spacer(Modifier.width(12.dp))
                CircleButton(Icons.Outlined.IosShare, "分享或保存", size = 46.dp, enabled = bytes != null) { bytes?.let(onShare) }
            }
            Box(Modifier.weight(1f).fillMaxWidth()) {
                val content = bytes
                when {
                    error != null -> Text(error!!, color = Palette.Danger, modifier = Modifier.align(Alignment.Center))
                    content == null -> CircularProgressIndicator(Modifier.align(Alignment.Center), color = Palette.Ink, strokeWidth = 2.dp)
                    else -> {
                        val text = remember(content) {
                            val s = content.decodeToString()
                            if (s.length > 400_000) s.take(400_000) + "\n\n…（内容过长，已截断，完整文件请分享或保存）" else s
                        }
                        // Markdown is rendered; plain text wraps; tabular data and code
                        // keep their lines intact and scroll sideways instead.
                        val markdown = attachment.mime.startsWith("text/markdown") || attachment.extension in setOf("md", "markdown")
                        val prose = markdown || attachment.mime.startsWith("text/plain")
                        val base = Modifier.fillMaxSize().verticalScroll(rememberScrollState())
                        if (markdown) SelectionContainer {
                            MarkdownView(text, base.padding(horizontal = 20.dp, vertical = 8.dp))
                        } else SelectionContainer {
                            Text(
                                text,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 13.sp,
                                lineHeight = 19.sp,
                                color = Palette.Ink,
                                softWrap = prose,
                                modifier = (if (prose) base else base.horizontalScroll(rememberScrollState()))
                                    .padding(horizontal = 16.dp, vertical = 8.dp),
                            )
                        }
                    }
                }
            }
        }
    }
}

/** "320 KB", "4.2 MB". */
fun sizeLabel(bytes: Long): String = when {
    bytes >= 1024L * 1024 -> "${(bytes * 10 / (1024 * 1024)) / 10.0} MB"
    bytes >= 1024 -> "${bytes / 1024} KB"
    else -> "$bytes B"
}
