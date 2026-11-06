package dev.icedot.app

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Apps
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextOverflow
import dev.icedot.shared.Skill
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.IconButton
import androidx.compose.material3.TextButton
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.ApiException
import dev.icedot.shared.Bot
import dev.icedot.shared.BotDraft
import dev.icedot.shared.BotLook
import dev.icedot.shared.userMessage
import kotlinx.coroutines.launch

/** 创建（editing == null）或编辑 Bot 的底部弹层。 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun BotEditorSheet(app: AppController, editing: Bot?, onDismiss: () -> Unit, onSaved: (Bot) -> Unit) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var name by remember { mutableStateOf(editing?.name ?: "") }
    var shape by remember { mutableStateOf(editing?.shape ?: BotLook.shapes.random()) }
    var color by remember { mutableStateOf(editing?.color ?: "#13B8A6") }
    var instructions by remember { mutableStateOf(editing?.instructions ?: "") }
    var showInstructions by remember { mutableStateOf(!editing?.instructions.isNullOrBlank()) }
    // null = every skill (the default for new bots and bots never customised).
    var enabledSkills by remember { mutableStateOf(editing?.skills?.toSet()) }
    LaunchedEffect(Unit) { app.loadSkills() }
    var saving by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val valid = name.trim().isNotEmpty() && name.trim().length <= 40

    fun save() {
        if (!valid || saving) return
        saving = true
        error = null
        scope.launch {
            try {
                val all = app.skills?.map { it.name }?.toSet()
                // Picking every skill means "follow the server", so new skills turn on too.
                val skills = enabledSkills?.takeUnless { all != null && it.containsAll(all) }?.sorted()
                val draft = BotDraft(name.trim(), shape, color, instructions.trim(), skills)
                val bot = if (editing == null) app.api.createBot(draft) else app.api.updateBot(editing.id, draft)
                app.upsertBot(bot)
                sheetState.hide()
                onSaved(bot)
            } catch (e: ApiException) {
                error = e.userMessage()
            } finally {
                saving = false
            }
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = Palette.Sheet,
        dragHandle = null,
    ) {
        // The action button is pinned below the scrolling form so it stays above
        // the keyboard while the name or instructions are being typed.
        Column(Modifier.fillMaxWidth().imePadding().navigationBarsPadding()) {
        Column(
            Modifier
                .fillMaxWidth()
                .weight(1f, fill = false)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 16.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 48.dp) {
                    scope.launch { sheetState.hide(); onDismiss() }
                }
                Spacer(Modifier.width(16.dp))
                Text(if (editing == null) "创建新 Bot" else "Bot 资料", fontSize = 20.sp, fontWeight = FontWeight.Medium)
            }
            Spacer(Modifier.height(24.dp))
            BotAvatar(shape, color, 120.dp, starred = editing?.isDefault == true)
            Spacer(Modifier.height(24.dp))
            RoundField(name, { if (it.length <= 40) name = it }, "为 Bot 取个名字", center = true, fontSize = 20)
            Spacer(Modifier.height(24.dp))
            FlowRow(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally),
                verticalArrangement = Arrangement.spacedBy(10.dp),
                maxItemsInEachRow = 5,
            ) {
                BotLook.shapes.forEach { s ->
                    val selected = s == shape
                    Box(
                        Modifier
                            .size(60.dp)
                            .border(if (selected) 2.dp else 0.dp, if (selected) Color(0xFFBDBDBD) else Color.Transparent, CircleShape)
                            .clickable { shape = s }
                            .padding(6.dp),
                        contentAlignment = Alignment.Center,
                    ) { BotAvatar(s, color, 46.dp) }
                }
            }
            Spacer(Modifier.height(24.dp))
            FlowRow(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterHorizontally),
                verticalArrangement = Arrangement.spacedBy(12.dp),
                maxItemsInEachRow = 6,
            ) {
                BotLook.colors.forEach { c ->
                    val selected = c == color
                    Box(
                        Modifier
                            .size(44.dp)
                            .border(if (selected) 2.dp else 0.dp, if (selected) Color(0xFFBDBDBD) else Color.Transparent, CircleShape)
                            .padding(5.dp)
                            .background(parseHexColor(c), CircleShape)
                            .clickable { color = c },
                    )
                }
            }
            Spacer(Modifier.height(20.dp))
            Row(
                Modifier.fillMaxWidth().clickable { showInstructions = !showInstructions }.padding(vertical = 8.dp, horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("设定", fontSize = 16.sp, fontWeight = FontWeight.Medium)
                Spacer(Modifier.width(6.dp))
                Text("告诉它扮演谁、怎么说话", fontSize = 13.sp, color = Palette.Muted, modifier = Modifier.weight(1f))
                Icon(if (showInstructions) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore, null, tint = Palette.Muted)
            }
            AnimatedVisibility(showInstructions) {
                RoundField(
                    instructions, { instructions = it }, "例如：你是一位耐心的英语老师，回答简洁。",
                    singleLine = false, minLines = 4, fontSize = 15,
                )
            }
            val available = app.skills
            if (!available.isNullOrEmpty()) {
                Spacer(Modifier.height(12.dp))
                Row(Modifier.fillMaxWidth().padding(vertical = 8.dp, horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("技能", fontSize = 16.sp, fontWeight = FontWeight.Medium)
                    Spacer(Modifier.width(6.dp))
                    Text("Bot 遇到相符的任务时会按技能说明来做", fontSize = 13.sp, color = Palette.Muted)
                }
                val on = enabledSkills ?: available.map { it.name }.toSet()
                Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface)) {
                    available.forEachIndexed { i, sk ->
                        if (i > 0) HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                        SkillRow(sk, checked = sk.name in on) { checked ->
                            enabledSkills = if (checked) on + sk.name else on - sk.name
                        }
                    }
                }
            }
            error?.let {
                Spacer(Modifier.height(12.dp))
                Text(it, color = Palette.Danger, fontSize = 14.sp)
            }
        }
        Box(Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, top = 8.dp, bottom = 16.dp)) {
            PrimaryButton(if (editing == null) "创建" else "保存", enabled = valid, loading = saving) { save() }
        }
        }
    }
}

@Composable
private fun SkillRow(skill: Skill, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable { onChange(!checked) }.padding(start = 16.dp, end = 12.dp, top = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(skill.displayTitle, fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
            Text(skill.summary, fontSize = 13.sp, color = Palette.Muted, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.width(12.dp))
        Switch(
            checked, onChange,
            colors = SwitchDefaults.colors(checkedTrackColor = Palette.Ink, checkedThumbColor = Color.White, uncheckedBorderColor = Palette.Faint),
        )
    }
}

/** 技能与应用：列出服务端提供的技能；第三方应用连接以后接入。 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AppsSheet(app: AppController, onDismiss: () -> Unit) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    LaunchedEffect(Unit) { app.loadSkills(force = true) }
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Palette.Sheet, dragHandle = null) {
        Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(start = 20.dp, end = 20.dp, top = 20.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 48.dp) { scope.launch { sheetState.hide(); onDismiss() } }
                Spacer(Modifier.width(16.dp))
                Text("技能与应用", fontSize = 20.sp, fontWeight = FontWeight.Medium)
            }
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                Spacer(Modifier.height(20.dp))
                Text("技能", fontSize = 16.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(start = 4.dp))
                Text(
                    "Bot 会在任务相符时自动使用，在 Bot 资料里可以单独开关。想要新技能，直接让 Bot 帮你装：发一个 GitHub 地址，或者描述你想要的能力让它自己写。",
                    fontSize = 13.sp, color = Palette.Muted, modifier = Modifier.padding(start = 4.dp, top = 2.dp, bottom = 10.dp),
                )
                val skills = app.skills
                when {
                    skills == null -> CircularProgressIndicator(Modifier.align(Alignment.CenterHorizontally).padding(16.dp), color = Palette.Ink, strokeWidth = 2.dp)
                    skills.isEmpty() -> Text("服务端还没有配置技能", color = Palette.Muted, fontSize = 14.sp, modifier = Modifier.padding(4.dp))
                    else -> Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface)) {
                        skills.forEachIndexed { i, sk ->
                            if (i > 0) HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                            var confirm by remember(sk.name) { mutableStateOf(false) }
                            Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 8.dp, top = 12.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                                Column(Modifier.weight(1f)) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Text(sk.displayTitle, fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                                        if (sk.installed) {
                                            Spacer(Modifier.width(6.dp))
                                            Text(
                                                "已安装", fontSize = 11.sp, color = Palette.Accent,
                                                modifier = Modifier.clip(RoundedCornerShape(6.dp)).background(Palette.Accent.copy(alpha = 0.1f)).padding(horizontal = 6.dp, vertical = 1.dp),
                                            )
                                        }
                                    }
                                    Text(sk.summary, fontSize = 13.sp, color = Palette.Muted)
                                }
                                if (sk.installed) {
                                    IconButton({ confirm = true }) { Icon(Icons.Outlined.Delete, "删除技能", tint = Palette.Muted) }
                                }
                            }
                            if (confirm) {
                                AlertDialog(
                                    onDismissRequest = { confirm = false },
                                    title = { Text("删除「${sk.displayTitle}」？") },
                                    text = { Text("你所有的 Bot 都将不能再使用这个技能。") },
                                    confirmButton = { TextButton({ confirm = false; app.deleteSkill(sk.name) }) { Text("删除", color = Palette.Danger) } },
                                    dismissButton = { TextButton({ confirm = false }) { Text("取消", color = Palette.Ink) } },
                                    containerColor = Palette.Surface,
                                )
                            }
                        }
                    }
                }
                Spacer(Modifier.height(24.dp))
                Text("连接应用", fontSize = 16.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(start = 4.dp))
                Row(
                    Modifier.fillMaxWidth().padding(top = 10.dp).clip(RoundedCornerShape(20.dp)).background(Palette.Surface).padding(16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Apps, null, tint = Palette.Faint, modifier = Modifier.size(28.dp))
                    Spacer(Modifier.width(12.dp))
                    Column {
                        Text("即将推出", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                        Text("以后可以把邮箱、日历、笔记等应用连接给 Bot 使用。", color = Palette.Muted, fontSize = 13.sp)
                    }
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }
}
