package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.PhotoLibrary
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import coil3.compose.AsyncImage
import dev.icedot.shared.Attachment
import dev.icedot.shared.IcedotApi

/** 多张图片叠放成卡片堆；单张直接显示。点击进入全屏查看。 */
@Composable
fun ImageStack(api: IcedotApi, attachments: List<Attachment>, modifier: Modifier = Modifier) {
    if (attachments.isEmpty()) return
    var viewerAt by remember { mutableStateOf<Int?>(null) }
    val cardShape = RoundedCornerShape(18.dp)
    Column(modifier) {
        Box(Modifier.width(250.dp).height(320.dp).clickable { viewerAt = 0 }) {
            val back = attachments.drop(1).take(2).asReversed()
            back.forEachIndexed { i, att ->
                val depth = back.size - i
                Box(
                    Modifier
                        .padding(start = (12 * depth).dp, top = (6 * depth).dp)
                        .size(width = 210.dp, height = 290.dp)
                        .rotate(4f * depth)
                        .clip(cardShape)
                        .background(Color(0xFFE3E3E5))
                        .border(1.dp, Color(0xFFD0D0D3), cardShape),
                ) {
                    AsyncImage(api.fileUrl(att), null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                }
            }
            Box(
                Modifier
                    .size(width = 210.dp, height = 290.dp)
                    .shadow(4.dp, cardShape)
                    .clip(cardShape)
                    .background(Color(0xFFE3E3E5))
                    .border(1.dp, Color(0xFFD0D0D3), cardShape),
            ) {
                AsyncImage(api.fileUrl(attachments.first()), null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            }
        }
        Row(Modifier.padding(start = 6.dp, top = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Outlined.PhotoLibrary, null, tint = Palette.Muted, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(4.dp))
            Text("${attachments.size} 张图片", color = Palette.Muted, fontSize = 14.sp)
        }
    }
    viewerAt?.let { start -> ImageViewer(api, attachments, start) { viewerAt = null } }
}

@Composable
fun ImageViewer(api: IcedotApi, attachments: List<Attachment>, start: Int, onDismiss: () -> Unit) {
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        val pager = rememberPagerState(initialPage = start) { attachments.size }
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            HorizontalPager(pager, Modifier.fillMaxSize()) { page ->
                AsyncImage(api.fileUrl(attachments[page]), null, contentScale = ContentScale.Fit, modifier = Modifier.fillMaxSize())
            }
            Row(Modifier.safeDrawingPadding().padding(16.dp).align(Alignment.TopStart), verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 44.dp, background = Color(0x55FFFFFF), tint = Color.White, onClick = onDismiss)
                Spacer(Modifier.width(12.dp))
                if (attachments.size > 1) Text("${pager.currentPage + 1} / ${attachments.size}", color = Color.White)
            }
        }
    }
}
