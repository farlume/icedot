package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Apps
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Extension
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.Approval
import dev.icedot.shared.ToolInfo

/**
 * A bot asks to install a skill; nothing is installed until the user taps 安装.
 * Shows what it is, where it came from and which files it brings.
 */
@Composable
fun ApprovalCard(chat: ChatController, approval: Approval) {
    approval.tool?.let { ToolApprovalCard(chat, approval, it); return }
    val info = approval.skill ?: return
    var busy by remember(approval.id, approval.status) { mutableStateOf(false) }
    var showFiles by remember(approval.id) { mutableStateOf(false) }
    val shape = RoundedCornerShape(18.dp)
    Column(
        Modifier
            .fillMaxWidth()
            .padding(top = 4.dp)
            .clip(shape)
            .border(1.dp, if (approval.pending) Palette.Accent.copy(alpha = 0.45f) else Color(0xFFE9E9EC), shape)
            .background(Palette.Surface)
            .padding(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Outlined.Extension, null, tint = Palette.Ink, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Text(
                when (approval.status) {
                    "approved" -> "已安装技能"
                    "rejected" -> "已拒绝安装"
                    "failed" -> "安装失败"
                    else -> if (info.replaces) "更新技能？" else "安装技能？"
                },
                fontSize = 13.sp,
                color = if (approval.status == "failed") Palette.Danger else Palette.Muted,
            )
        }
        Spacer(Modifier.height(6.dp))
        Text(info.title.ifBlank { info.name }, fontSize = 17.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
        if (info.title.isNotBlank() && info.title != info.name) {
            Text(info.name, fontSize = 12.sp, color = Palette.Muted, fontFamily = FontFamily.Monospace)
        }
        Spacer(Modifier.height(6.dp))
        Text(info.description, fontSize = 14.sp, lineHeight = 20.sp, color = Palette.Ink, maxLines = 6, overflow = TextOverflow.Ellipsis)
        Spacer(Modifier.height(8.dp))
        Meta("来源", info.from)
        info.compatibility?.takeIf { it.isNotBlank() }?.let { Meta("运行要求", it) }
        info.license?.takeIf { it.isNotBlank() }?.let { Meta("许可", it) }
        if (info.connects.isNotEmpty()) Meta("连接", info.connects.joinToString("、"))
        Text(
            "${info.files.size} 个文件" + if (showFiles) "  收起" else "  查看",
            fontSize = 12.sp,
            color = Palette.Accent,
            modifier = Modifier.padding(top = 4.dp).clickable { showFiles = !showFiles },
        )
        if (showFiles) {
            Text(
                info.files.joinToString("\n"),
                fontSize = 12.sp, lineHeight = 17.sp, fontFamily = FontFamily.Monospace, color = Palette.Muted,
                modifier = Modifier.padding(top = 4.dp).fillMaxWidth().clip(RoundedCornerShape(10.dp)).background(Palette.Sheet).padding(10.dp),
            )
        }
        approval.error?.takeIf { approval.status == "failed" }?.let {
            Text(it, fontSize = 13.sp, color = Palette.Danger, modifier = Modifier.padding(top = 6.dp))
        }
        if (approval.pending) {
            Spacer(Modifier.height(12.dp))
            Text(
                "技能的说明会成为 Bot 的工作指引，脚本会在沙箱里运行。只安装你信任的来源。",
                fontSize = 12.sp, lineHeight = 17.sp, color = Palette.Muted,
            )
            Spacer(Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                PillButton("拒绝", Palette.Chip, Palette.Ink, Icons.Outlined.Close, enabled = !busy, modifier = Modifier.weight(1f)) {
                    busy = true
                    chat.resolveApproval(approval.id, approve = false)
                }
                PillButton(if (info.replaces) "更新" else "安装", Palette.Ink, Color.White, Icons.Outlined.Check, enabled = !busy, modifier = Modifier.weight(1f)) {
                    busy = true
                    chat.resolveApproval(approval.id, approve = true)
                }
            }
        }
    }
}

/**
 * A bot wants to run an action of a connected app that may change data
 * (send, create, delete…). The turn waits until the user decides.
 */
@Composable
private fun ToolApprovalCard(chat: ChatController, approval: Approval, info: ToolInfo) {
    var busy by remember(approval.id, approval.status) { mutableStateOf(false) }
    val shape = RoundedCornerShape(18.dp)
    Column(
        Modifier
            .fillMaxWidth()
            .padding(top = 4.dp)
            .clip(shape)
            .border(1.dp, if (approval.pending) Palette.Accent.copy(alpha = 0.45f) else Color(0xFFE9E9EC), shape)
            .background(Palette.Surface)
            .padding(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Outlined.Apps, null, tint = Palette.Ink, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Text(
                when (approval.status) {
                    "approved" -> if (approval.error != null) "已允许 · 执行出错" else "已允许"
                    "rejected" -> "已拒绝"
                    "failed" -> "未执行"
                    else -> "允许 Bot 执行这个操作？"
                },
                fontSize = 13.sp,
                color = if (approval.status == "failed" || approval.error != null) Palette.Danger else Palette.Muted,
            )
        }
        Spacer(Modifier.height(6.dp))
        Text(info.title.ifBlank { info.tool }, fontSize = 17.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
        Text("${info.skillTitle.ifBlank { info.skill }} · ${info.host}", fontSize = 12.sp, color = Palette.Muted)
        info.description?.takeIf { it.isNotBlank() }?.let {
            Spacer(Modifier.height(6.dp))
            Text(it, fontSize = 13.sp, lineHeight = 18.sp, color = Palette.Ink, maxLines = 3, overflow = TextOverflow.Ellipsis)
        }
        if (info.arguments.isNotBlank() && info.arguments != "{}") {
            Text(
                info.arguments,
                fontSize = 12.sp, lineHeight = 17.sp, fontFamily = FontFamily.Monospace, color = Palette.Ink,
                maxLines = 14, overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 8.dp).fillMaxWidth().clip(RoundedCornerShape(10.dp)).background(Palette.Sheet).padding(10.dp),
            )
        }
        approval.error?.let {
            Text(it, fontSize = 13.sp, color = Palette.Danger, modifier = Modifier.padding(top = 6.dp), maxLines = 4, overflow = TextOverflow.Ellipsis)
        }
        if (approval.pending) {
            Spacer(Modifier.height(12.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                PillButton("拒绝", Palette.Chip, Palette.Ink, Icons.Outlined.Close, enabled = !busy, modifier = Modifier.weight(1f)) {
                    busy = true
                    chat.resolveApproval(approval.id, approve = false)
                }
                PillButton("允许", Palette.Ink, Color.White, Icons.Outlined.Check, enabled = !busy, modifier = Modifier.weight(1f)) {
                    busy = true
                    chat.resolveApproval(approval.id, approve = true)
                }
            }
        }
    }
}

@Composable
private fun Meta(label: String, value: String) {
    Row(Modifier.padding(top = 2.dp)) {
        Text(label, fontSize = 12.sp, color = Palette.Muted, modifier = Modifier.width(64.dp))
        Text(value, fontSize = 12.sp, color = Palette.Ink, maxLines = 3, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
private fun PillButton(
    label: String,
    bg: Color,
    fg: Color,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    enabled: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    Row(
        modifier
            .height(42.dp)
            .clip(RoundedCornerShape(21.dp))
            .background(if (enabled) bg else bg.copy(alpha = 0.5f))
            .clickable(enabled = enabled, onClick = onClick),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, null, tint = fg, modifier = Modifier.size(16.dp))
        Spacer(Modifier.width(6.dp))
        Text(label, color = fg, fontSize = 15.sp, fontWeight = FontWeight.Medium)
    }
}
