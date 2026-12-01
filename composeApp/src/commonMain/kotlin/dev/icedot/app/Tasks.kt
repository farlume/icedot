package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.ApiException
import dev.icedot.shared.ScheduleDraft
import dev.icedot.shared.ScheduledTask
import dev.icedot.shared.TasksResponse
import dev.icedot.shared.userMessage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private enum class ScheduleMode(val label: String) {
    Cron("Cron 表达式"),
    Every("固定间隔"),
    Once("单次延时"),
}

private val cronPresets = listOf(
    "每天 09:00" to "0 9 * * *",
    "工作日 09:00" to "0 9 * * 1-5",
    "每小时" to "0 * * * *",
    "每周一 10:00" to "0 10 * * 1",
)

/**
 * 单个智能体的定时任务管理：支持查看、新建（Cron / 固定间隔 / 单次延时）和取消。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TasksSheet(app: AppController, botId: String, onDismiss: () -> Unit) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var tasks by remember { mutableStateOf<TasksResponse?>(null) }
    var confirm by remember { mutableStateOf<Pair<String, String>?>(null) }
    var creating by remember { mutableStateOf(false) }

    suspend fun load() {
        try {
            tasks = app.api.tasks(botId)
        } catch (e: ApiException) {
            app.report(e)
        }
    }

    LaunchedEffect(botId) {
        while (true) {
            load()
            delay(15_000)
        }
    }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Palette.Sheet, dragHandle = null) {
        Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(start = 20.dp, end = 20.dp, top = 20.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 44.dp) { scope.launch { sheetState.hide(); onDismiss() } }
                Spacer(Modifier.width(14.dp))
                Text("定时任务", fontSize = 20.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                Row(
                    Modifier
                        .clip(RoundedCornerShape(18.dp))
                        .background(Palette.Ink)
                        .clickable { creating = true }
                        .padding(horizontal = 12.dp, vertical = 7.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Add, null, tint = Palette.OnInk, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("新建", color = Palette.OnInk, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                }
            }
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                Spacer(Modifier.height(14.dp))
                Text(
                    "到点会自动向智能体发送设定好的指令；也可以在电脑终端通过 ice schedule create 管理。",
                    fontSize = 13.sp,
                    color = Palette.Muted,
                    modifier = Modifier.padding(horizontal = 4.dp),
                )
                Spacer(Modifier.height(14.dp))
                val t = tasks
                when {
                    t == null -> CircularProgressIndicator(Modifier.align(Alignment.CenterHorizontally).padding(24.dp), color = Palette.Ink, strokeWidth = 2.dp)
                    t.schedules.isEmpty() -> Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(20.dp))
                            .background(Palette.Surface)
                            .padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Icon(Icons.Outlined.Schedule, null, tint = Palette.Faint, modifier = Modifier.size(34.dp))
                        Spacer(Modifier.height(8.dp))
                        Text("还没有定时任务", fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                        Spacer(Modifier.height(4.dp))
                        Text("点击右上角「新建」定时让智能体巡检代码、跑测试或定时汇报", fontSize = 12.sp, color = Palette.Muted)
                    }
                    else -> Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface)) {
                        t.schedules.forEachIndexed { i, s ->
                            if (i > 0) HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                            Row(
                                Modifier.fillMaxWidth().padding(start = 16.dp, end = 6.dp, top = 12.dp, bottom = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Text(s.prompt, fontSize = 15.sp, color = Palette.Ink, maxLines = 3, overflow = TextOverflow.Ellipsis)
                                    Text(
                                        "下次 ${s.nextText} · ${s.repeatText}" + if (s.runs > 0) " · 已运行 ${s.runs} 次" else "",
                                        fontSize = 12.sp,
                                        color = Palette.Muted,
                                        modifier = Modifier.padding(top = 3.dp),
                                    )
                                }
                                TextButton({ confirm = s.id to "取消这个定时任务？" }) {
                                    Text("取消", color = Palette.Danger, fontSize = 14.sp)
                                }
                            }
                        }
                    }
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }

    if (creating) {
        CreateScheduleSheet(
            app = app,
            botId = botId,
            onDismiss = { creating = false },
            onCreated = {
                creating = false
                scope.launch { load() }
            },
        )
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

/**
 * 全局定时任务总览（在「我的」页面打开）：列出账号下全部智能体的定时任务，支持跳转对话或取消。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AllSchedulesSheet(app: AppController, onDismiss: () -> Unit) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var schedules by remember { mutableStateOf<List<ScheduledTask>?>(null) }
    var confirmCancel by remember { mutableStateOf<ScheduledTask?>(null) }

    suspend fun load() {
        try {
            schedules = app.api.allSchedules()
        } catch (e: ApiException) {
            app.report(e)
            schedules = emptyList()
        }
    }

    LaunchedEffect(Unit) { load() }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Palette.Sheet, dragHandle = null) {
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(max = 580.dp)
                .navigationBarsPadding()
                .padding(start = 20.dp, end = 20.dp, top = 20.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 44.dp) { scope.launch { sheetState.hide(); onDismiss() } }
                Spacer(Modifier.width(14.dp))
                Text("全部定时任务", fontSize = 20.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
            }
            Spacer(Modifier.height(14.dp))
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                val list = schedules
                when {
                    list == null -> Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(color = Palette.Ink, strokeWidth = 2.dp)
                    }
                    list.isEmpty() -> Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(20.dp))
                            .background(Palette.Surface)
                            .padding(26.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Icon(Icons.Outlined.Schedule, null, tint = Palette.Faint, modifier = Modifier.size(36.dp))
                        Spacer(Modifier.height(8.dp))
                        Text("暂无运行中的定时任务", fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                        Spacer(Modifier.height(4.dp))
                        Text("进入任意智能体对话页的右上角菜单，即可为其创建定时任务。", fontSize = 12.sp, color = Palette.Muted)
                    }
                    else -> Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface)) {
                        list.forEachIndexed { idx, task ->
                            if (idx > 0) HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                            val bot = app.bot(task.botId)
                            Row(
                                Modifier
                                    .fillMaxWidth()
                                    .clickable(enabled = task.botId.isNotBlank()) {
                                        scope.launch {
                                            sheetState.hide()
                                            onDismiss()
                                            app.open(Screen.Chat(task.botId))
                                        }
                                    }
                                    .padding(start = 14.dp, end = 6.dp, top = 12.dp, bottom = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                BotAvatar(bot?.shape ?: "round", bot?.color ?: "#7A7A7A", 36.dp)
                                Spacer(Modifier.width(12.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        bot?.name ?: task.botName.ifBlank { "智能体" },
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = Palette.Accent,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        task.prompt,
                                        fontSize = 14.sp,
                                        color = Palette.Ink,
                                        maxLines = 2,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.padding(top = 2.dp),
                                    )
                                    Text(
                                        "下次 ${task.nextText} · ${task.repeatText}" + if (task.runs > 0) " · 已运行 ${task.runs} 次" else "",
                                        fontSize = 11.sp,
                                        color = Palette.Muted,
                                        modifier = Modifier.padding(top = 3.dp),
                                    )
                                }
                                TextButton({ confirmCancel = task }) {
                                    Text("取消", color = Palette.Danger, fontSize = 13.sp)
                                }
                            }
                        }
                    }
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }

    confirmCancel?.let { task ->
        AlertDialog(
            onDismissRequest = { confirmCancel = null },
            title = { Text("取消这个定时任务？") },
            text = { Text(task.prompt, maxLines = 3, overflow = TextOverflow.Ellipsis) },
            confirmButton = {
                TextButton({
                    confirmCancel = null
                    scope.launch {
                        try {
                            app.api.cancelSchedule(task.id)
                            app.toast = "已取消定时任务"
                        } catch (e: ApiException) {
                            app.report(e)
                        }
                        load()
                    }
                }) { Text("确定取消", color = Palette.Danger) }
            },
            dismissButton = { TextButton({ confirmCancel = null }) { Text("保留", color = Palette.Ink) } },
            containerColor = Palette.Surface,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
private fun CreateScheduleSheet(
    app: AppController,
    botId: String,
    onDismiss: () -> Unit,
    onCreated: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var mode by remember { mutableStateOf(ScheduleMode.Cron) }
    var cronExpr by remember { mutableStateOf("0 9 * * *") }
    var minutesText by remember { mutableStateOf("60") }
    var prompt by remember { mutableStateOf("") }
    var saving by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    val valid = prompt.trim().isNotEmpty() && when (mode) {
        ScheduleMode.Cron -> cronExpr.trim().isNotEmpty()
        ScheduleMode.Every -> (minutesText.toIntOrNull() ?: 0) >= 5
        ScheduleMode.Once -> (minutesText.toIntOrNull() ?: 0) >= 1
    }

    ModalBottomSheet(
        onDismissRequest = { if (!saving) onDismiss() },
        sheetState = sheetState,
        containerColor = Palette.Sheet,
        dragHandle = null,
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .imePadding()
                .navigationBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 20.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 42.dp, enabled = !saving) {
                    scope.launch { sheetState.hide(); onDismiss() }
                }
                Spacer(Modifier.width(12.dp))
                Text("新建定时任务", fontSize = 19.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
            }

            // 模式选择卡片
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(20.dp))
                    .background(Palette.Surface)
                    .padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(16.dp))
                        .background(Palette.Background)
                        .padding(4.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    ScheduleMode.entries.forEach { m ->
                        val picked = m == mode
                        Box(
                            Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(12.dp))
                                .background(if (picked) Palette.Ink else Color.Transparent)
                                .clickable { mode = m; error = null }
                                .padding(vertical = 8.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                m.label,
                                fontSize = 12.sp,
                                fontWeight = if (picked) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (picked) Palette.OnInk else Palette.Muted,
                            )
                        }
                    }
                }

                when (mode) {
                    ScheduleMode.Cron -> {
                        FormField(
                            value = cronExpr,
                            onValueChange = { cronExpr = it; error = null },
                            label = "5 段 Cron（分 时 日 月 周）",
                            placeholder = "0 9 * * *",
                            monospace = true,
                        )
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            cronPresets.forEach { (label, expr) ->
                                val picked = cronExpr.trim() == expr
                                Text(
                                    label,
                                    fontSize = 12.sp,
                                    color = if (picked) Palette.Accent else Palette.Muted,
                                    fontWeight = if (picked) FontWeight.Medium else FontWeight.Normal,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(if (picked) Palette.Accent.copy(alpha = 0.12f) else Palette.Chip)
                                        .clickable { cronExpr = expr }
                                        .padding(horizontal = 10.dp, vertical = 5.dp),
                                )
                            }
                        }
                    }
                    ScheduleMode.Every -> {
                        FormField(
                            value = minutesText,
                            onValueChange = { minutesText = it.filter(Char::isDigit); error = null },
                            label = "每隔多少分钟运行（至少 5 分钟）",
                            placeholder = "60",
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        )
                    }
                    ScheduleMode.Once -> {
                        FormField(
                            value = minutesText,
                            onValueChange = { minutesText = it.filter(Char::isDigit); error = null },
                            label = "多少分钟后运行一次",
                            placeholder = "30",
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        )
                    }
                }

                FormField(
                    value = prompt,
                    onValueChange = { prompt = it; error = null },
                    label = "到点发送给智能体的指令",
                    placeholder = "例如：拉取最新代码并跑一遍测试，有问题汇报给我",
                    singleLine = false,
                    minLines = 3,
                )

                error?.let { Text(it, color = Palette.Danger, fontSize = 12.sp) }
            }

            PrimaryButton(
                text = "创建定时任务",
                enabled = valid,
                loading = saving,
            ) {
                saving = true
                error = null
                scope.launch {
                    try {
                        val draft = when (mode) {
                            ScheduleMode.Cron -> ScheduleDraft(prompt = prompt.trim(), cronExpr = cronExpr.trim())
                            ScheduleMode.Every -> ScheduleDraft(prompt = prompt.trim(), everyMinutes = minutesText.toInt())
                            ScheduleMode.Once -> ScheduleDraft(prompt = prompt.trim(), inMinutes = minutesText.toInt())
                        }
                        app.api.createTask(botId, draft)
                        app.toast = "定时任务已创建"
                        sheetState.hide()
                        onCreated()
                    } catch (e: ApiException) {
                        error = e.userMessage()
                    } finally {
                        saving = false
                    }
                }
            }
        }
    }
}
