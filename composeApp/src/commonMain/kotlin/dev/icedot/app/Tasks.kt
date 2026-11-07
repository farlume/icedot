package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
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
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.ApiException
import dev.icedot.shared.TasksResponse
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * The bot's scheduled tasks and background jobs. Both are created by the bot
 * itself in conversation; here the user can see and cancel them.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TasksSheet(app: AppController, botId: String, onDismiss: () -> Unit) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var tasks by remember { mutableStateOf<TasksResponse?>(null) }
    var confirm by remember { mutableStateOf<Pair<String, String>?>(null) } // id, label
    suspend fun load() {
        try {
            tasks = app.api.tasks(botId)
        } catch (e: ApiException) {
            app.report(e)
        }
    }
    LaunchedEffect(botId) {
        while (true) { // running jobs change over time
            load()
            delay(15_000)
        }
    }
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Palette.Sheet, dragHandle = null) {
        Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(start = 20.dp, end = 20.dp, top = 20.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 48.dp) { scope.launch { sheetState.hide(); onDismiss() } }
                Spacer(Modifier.width(16.dp))
                Text("任务", fontSize = 20.sp, fontWeight = FontWeight.Medium)
            }
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                val t = tasks
                if (t == null) {
                    CircularProgressIndicator(Modifier.align(Alignment.CenterHorizontally).padding(24.dp), color = Palette.Ink, strokeWidth = 2.dp)
                } else {
                    Section("定时任务", "让 Bot「每天早上 8 点整理新闻」「两小时后看看结果」，它会自己设好，到点自动执行。")
                    if (t.schedules.isEmpty()) {
                        Empty("还没有定时任务")
                    } else {
                        Card {
                            t.schedules.forEachIndexed { i, s ->
                                if (i > 0) HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                                TaskRow(
                                    title = s.prompt,
                                    meta = "下次 ${s.nextText} · ${s.repeatText}" + if (s.runs > 0) " · 已运行 ${s.runs} 次" else "",
                                    action = "取消",
                                ) { confirm = s.id to "取消这个定时任务？" }
                            }
                        }
                    }
                    Spacer(Modifier.height(24.dp))
                    Section("后台任务", "耗时很长的命令（批量处理、抓取、渲染）Bot 会放到后台跑，最长 3 天，结束后自动告诉你结果。")
                    if (t.jobs.isEmpty()) {
                        Empty("还没有后台任务")
                    } else {
                        Card {
                            t.jobs.forEachIndexed { i, j ->
                                if (i > 0) HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                                TaskRow(
                                    title = j.title.ifBlank { j.command },
                                    meta = "${j.statusText} · ${j.detail}",
                                    metaColor = when (j.status) {
                                        "running" -> Palette.Accent
                                        "failed", "timeout", "lost" -> Palette.Danger
                                        else -> Palette.Muted
                                    },
                                    code = j.command,
                                    action = if (j.running) "停止" else null,
                                ) { confirm = j.id to "停止这个后台任务？" }
                            }
                        }
                    }
                    Spacer(Modifier.height(24.dp))
                }
            }
        }
    }
    confirm?.let { (id, label) ->
        AlertDialog(
            onDismissRequest = { confirm = null },
            title = { Text(label) },
            confirmButton = {
                TextButton({
                    confirm = null
                    scope.launch {
                        try {
                            app.api.cancelTask(botId, id)
                        } catch (e: ApiException) {
                            app.report(e)
                        }
                        load()
                    }
                }) { Text("确定", color = Palette.Danger) }
            },
            dismissButton = { TextButton({ confirm = null }) { Text("不了", color = Palette.Ink) } },
            containerColor = Palette.Surface,
        )
    }
}

@Composable
private fun Section(title: String, hint: String) {
    Spacer(Modifier.height(20.dp))
    Text(title, fontSize = 16.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(start = 4.dp))
    Text(hint, fontSize = 13.sp, color = Palette.Muted, modifier = Modifier.padding(start = 4.dp, top = 2.dp, bottom = 10.dp))
}

@Composable
private fun Empty(text: String) {
    Text(text, fontSize = 14.sp, color = Palette.Muted, modifier = Modifier.padding(start = 4.dp, bottom = 4.dp))
}

@Composable
private fun Card(content: @Composable () -> Unit) {
    Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface)) { content() }
}

@Composable
private fun TaskRow(
    title: String,
    meta: String,
    metaColor: androidx.compose.ui.graphics.Color = Palette.Muted,
    code: String? = null,
    action: String?,
    onAction: () -> Unit,
) {
    Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 4.dp, top = 12.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 15.sp, color = Palette.Ink, maxLines = 3, overflow = TextOverflow.Ellipsis)
            Text(meta, fontSize = 12.sp, color = metaColor, modifier = Modifier.padding(top = 2.dp))
            if (code != null && code != title) {
                Text(
                    code, fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = Palette.Muted, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = 4.dp),
                )
            }
        }
        if (action != null) {
            TextButton(onAction) { Text(action, color = Palette.Danger, fontSize = 14.sp) }
        }
    }
}
