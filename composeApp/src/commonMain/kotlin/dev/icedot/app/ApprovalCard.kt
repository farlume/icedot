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
import androidx.compose.material.icons.outlined.EditNote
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
import dev.icedot.shared.InstructionsInfo
import dev.icedot.shared.ToolInfo

/**
 * A bot asks to install a skill; nothing is installed until the user taps 安装.
 * Shows what it is, where it came from and which files it brings.
 */
@Composable
fun ApprovalCard(chat: ChatController, approval: Approval) {
    approval.tool?.let { ToolApprovalCard(chat, approval, it); return }
    approval.instructions?.let { InstructionsApprovalCard(chat, approval, it); return }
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

/**
 * A bot proposes to rewrite its own setting (the instructions in its profile).
 * Shows a line diff; nothing changes until the user confirms.
 */
@Composable
private fun InstructionsApprovalCard(chat: ChatController, approval: Approval, info: InstructionsInfo) {
    var busy by remember(approval.id, approval.status) { mutableStateOf(false) }
    var expanded by remember(approval.id) { mutableStateOf(false) }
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
            Icon(Icons.Outlined.EditNote, null, tint = Palette.Ink, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Text(
                when (approval.status) {
                    "approved" -> "已修改设定"
                    "rejected" -> "已拒绝修改"
                    "failed" -> "未修改"
                    else -> "修改 Bot 的设定？"
                },
                fontSize = 13.sp,
                color = if (approval.status == "failed") Palette.Danger else Palette.Muted,
            )
        }
        if (info.reason.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(info.reason, fontSize = 15.sp, lineHeight = 21.sp, color = Palette.Ink)
        }
        val lines = remember(info) { lineDiff(info.old, info.new) }
        val collapsed = !expanded && lines.size > 12
        Column(
            Modifier.padding(top = 8.dp).fillMaxWidth().clip(RoundedCornerShape(10.dp)).background(Palette.Sheet).padding(vertical = 8.dp),
        ) {
            (if (collapsed) lines.take(12) else lines).forEach { (op, text) ->
                Text(
                    (if (op == '+') "+ " else if (op == '-') "− " else "  ") + text,
                    fontSize = 13.sp, lineHeight = 19.sp,
                    color = when (op) { '+' -> Color(0xFF1A7F37); '-' -> Color(0xFFB42318); else -> Palette.Muted },
                    modifier = Modifier.fillMaxWidth()
                        .background(when (op) { '+' -> Color(0x1A2DA44E); '-' -> Color(0x14D92D20); else -> Color.Transparent })
                        .padding(horizontal = 10.dp),
                )
            }
        }
        if (lines.size > 12) {
            Text(
                if (expanded) "收起" else "展开全部（${lines.size} 行）",
                fontSize = 12.sp, color = Palette.Accent,
                modifier = Modifier.padding(top = 6.dp).clickable { expanded = !expanded },
            )
        }
        approval.error?.takeIf { approval.status == "failed" }?.let {
            Text(it, fontSize = 13.sp, color = Palette.Danger, modifier = Modifier.padding(top = 6.dp))
        }
        if (approval.pending) {
            Spacer(Modifier.height(12.dp))
            Text("确认后从下一条回复起生效，也可以随时在 Bot 资料里改回来。", fontSize = 12.sp, lineHeight = 17.sp, color = Palette.Muted)
            Spacer(Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                PillButton("拒绝", Palette.Chip, Palette.Ink, Icons.Outlined.Close, enabled = !busy, modifier = Modifier.weight(1f)) {
                    busy = true
                    chat.resolveApproval(approval.id, approve = false)
                }
                PillButton("确认修改", Palette.Ink, Color.White, Icons.Outlined.Check, enabled = !busy, modifier = Modifier.weight(1f)) {
                    busy = true
                    chat.resolveApproval(approval.id, approve = true)
                }
            }
        }
    }
}

/** Line diff via LCS: each line tagged ' ' (kept), '-' (removed) or '+' (added). */
internal fun lineDiff(old: String, new: String): List<Pair<Char, String>> {
    val a = if (old.isEmpty()) emptyList() else old.lines()
    val b = if (new.isEmpty()) emptyList() else new.lines()
    val dp = Array(a.size + 1) { IntArray(b.size + 1) }
    for (i in a.indices.reversed()) for (j in b.indices.reversed()) {
        dp[i][j] = if (a[i] == b[j]) dp[i + 1][j + 1] + 1 else maxOf(dp[i + 1][j], dp[i][j + 1])
    }
    val out = mutableListOf<Pair<Char, String>>()
    var i = 0
    var j = 0
    while (i < a.size && j < b.size) {
        when {
            a[i] == b[j] -> { out += ' ' to a[i]; i++; j++ }
            dp[i + 1][j] >= dp[i][j + 1] -> { out += '-' to a[i]; i++ }
            else -> { out += '+' to b[j]; j++ }
        }
    }
    while (i < a.size) out += '-' to a[i++]
    while (j < b.size) out += '+' to b[j++]
    return out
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
