package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.GppGood
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.Approval
import dev.icedot.shared.QuickPrompt
import kotlinx.coroutines.launch

/** Horizontal one-tap quick prompts bar shown above the chat input bar. */
@Composable
fun QuickPromptsBar(
    app: AppController,
    botId: String,
    onSelect: (String) -> Unit,
) {
    val scope = rememberCoroutineScope()
    val items = remember(botId) { mutableStateListOf<QuickPrompt>() }
    var showManage by remember { mutableStateOf(false) }

    LaunchedEffect(botId) {
        runCatching { app.api.prompts(botId) }.onSuccess { list ->
            items.clear()
            items.addAll(list)
        }
    }

    Row(
        Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        items.forEach { item ->
            Row(
                Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(Palette.Surface)
                    .border(1.dp, Palette.Border, RoundedCornerShape(999.dp))
                    .clickable { onSelect(item.prompt) }
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(item.label, fontSize = 12.sp, color = Palette.Ink, maxLines = 1)
            }
        }
        Row(
            Modifier
                .clip(RoundedCornerShape(999.dp))
                .background(Palette.Surface)
                .border(1.dp, Palette.Border, RoundedCornerShape(999.dp))
                .clickable { showManage = true }
                .padding(horizontal = 10.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Outlined.Add, contentDescription = "快捷指令", tint = Palette.Muted, modifier = Modifier.size(14.dp))
            Spacer(Modifier.width(3.dp))
            Text("快捷指令", fontSize = 12.sp, color = Palette.Muted)
        }
    }

    if (showManage) {
        var label by remember { mutableStateOf("") }
        var prompt by remember { mutableStateOf("") }
        var saving by remember { mutableStateOf(false) }

        AlertDialog(
            onDismissRequest = { showManage = false },
            title = { Text("快捷指令", fontWeight = FontWeight.SemiBold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    if (items.isNotEmpty()) {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            items.forEach { item ->
                                Row(
                                    Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(Palette.Surface)
                                        .padding(horizontal = 10.dp, vertical = 8.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Column(Modifier.weight(1f)) {
                                        Text(item.label, fontSize = 13.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                                        Text(item.prompt, fontSize = 11.sp, color = Palette.Muted, maxLines = 1)
                                    }
                                    Icon(
                                        Icons.Outlined.DeleteOutline,
                                        contentDescription = "删除",
                                        tint = Palette.Muted,
                                        modifier = Modifier
                                            .size(18.dp)
                                            .clickable {
                                                scope.launch {
                                                    runCatching { app.api.deletePrompt(botId, item.id) }
                                                        .onSuccess { items.removeAll { it.id == item.id } }
                                                }
                                            },
                                    )
                                }
                            }
                        }
                    }
                    OutlinedTextField(
                        value = label,
                        onValueChange = { label = it },
                        label = { Text("标题（如：每日简报）") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(
                        value = prompt,
                        onValueChange = { prompt = it },
                        label = { Text("指令内容") },
                        minLines = 2,
                        maxLines = 4,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = !saving && prompt.isNotBlank(),
                    onClick = {
                        saving = true
                        scope.launch {
                            runCatching { app.api.addPrompt(botId, label.trim(), prompt.trim()) }
                                .onSuccess { created ->
                                    items.add(created)
                                    label = ""
                                    prompt = ""
                                    app.toast = "已添加快捷指令"
                                }
                                .onFailure { app.toast = it.message ?: "添加失败" }
                            saving = false
                        }
                    },
                ) { Text("添加") }
            },
            dismissButton = {
                TextButton(onClick = { showManage = false }) { Text("关闭") }
            },
        )
    }
}

/** Interactive Human-in-the-Loop approval card rendered on messages with an [Approval]. */
@Composable
fun ApprovalCard(
    approval: Approval,
    onDecide: (Boolean) -> Unit,
) {
    var localStatus by remember(approval.id, approval.status) { mutableStateOf(approval.status) }
    var busy by remember(approval.id) { mutableStateOf(false) }

    Column(
        Modifier
            .fillMaxWidth()
            .padding(top = 8.dp)
            .clip(RoundedCornerShape(14.dp))
            .background(Palette.Background)
            .border(1.dp, Palette.Border, RoundedCornerShape(14.dp))
            .padding(12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                Icons.Outlined.GppGood,
                contentDescription = null,
                tint = if (localStatus == "pending") Palette.Accent else Palette.Muted,
                modifier = Modifier.size(16.dp),
            )
            Spacer(Modifier.width(6.dp))
            Text(
                when (localStatus) {
                    "pending" -> "需要你的审批"
                    "approved" -> "已允许执行"
                    "denied" -> "已拒绝"
                    else -> "审批已超时"
                },
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                color = Palette.Ink,
            )
            if (approval.kind.isNotBlank()) {
                Spacer(Modifier.width(8.dp))
                Text(
                    approval.kind,
                    fontSize = 11.sp,
                    color = Palette.Muted,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .background(Palette.Surface)
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                )
            }
        }
        if (localStatus == "pending") {
            Spacer(Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(
                    enabled = !busy,
                    onClick = {
                        busy = true
                        localStatus = "approved"
                        onDecide(true)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = Palette.Success),
                    shape = RoundedCornerShape(999.dp),
                ) {
                    Icon(Icons.Outlined.Check, contentDescription = null, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("允许执行", fontSize = 13.sp)
                }
                OutlinedButton(
                    enabled = !busy,
                    onClick = {
                        busy = true
                        localStatus = "denied"
                        onDecide(false)
                    },
                    shape = RoundedCornerShape(999.dp),
                ) {
                    Icon(Icons.Outlined.Close, contentDescription = null, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("拒绝", fontSize = 13.sp)
                }
            }
        }
    }
}
