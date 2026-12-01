package dev.icedot.app

import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Stop
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.Message
import dev.icedot.shared.MessageStatus
import dev.icedot.shared.Role
import dev.icedot.shared.ToolCall
import kotlinx.coroutines.delay

/** What the chat list renders: a plain message, or the tool steps of one turn as a timeline. */
sealed interface ChatItem {
    val key: String

    data class Msg(val message: Message) : ChatItem {
        override val key get() = message.id
    }

    /** [replyMs]: time the model then spent writing the turn's final reply. */
    data class Steps(val messages: List<Message>, val steps: List<Step>, val replyMs: Long = 0) : ChatItem {
        override val key get() = "steps:" + messages.first().id
    }
}

sealed interface Step {
    /** Text the model wrote alongside its tool calls ("先看看数据…"). */
    data class Note(val id: String, val text: String) : Step

    /** One tool call and, once it finished, its result. */
    data class Tool(val call: ToolCall, val result: Message?) : Step

    /** The model is working out its next move. */
    data class Thinking(val id: String) : Step
}

private fun Message.isProcess() =
    role == Role.TOOL || (role == Role.ASSISTANT && toolCalls.isNotEmpty())

/**
 * Folds runs of tool-calling assistant messages and their tool results into
 * one [ChatItem.Steps], so a turn reads as: user → timeline → final reply.
 * An empty, still-streaming assistant message right after such a run is the
 * model's next step being prepared and joins the timeline as [Step.Thinking].
 */
fun groupTimeline(messages: List<Message>): List<ChatItem> {
    val results = messages.filter { it.role == Role.TOOL && it.toolCallId != null }.associateBy { it.toolCallId }
    val out = mutableListOf<ChatItem>()
    var run = mutableListOf<Message>()

    fun flush() {
        if (run.isEmpty()) return
        val steps = mutableListOf<Step>()
        for (m in run) {
            when (m.role) {
                Role.ASSISTANT -> {
                    if (m.text.isNotBlank()) steps += Step.Note(m.id, m.text.trim())
                    m.toolCalls.forEach { steps += Step.Tool(it, results[it.id]) }
                }
                Role.TOOL -> if (m.toolCallId == null) steps += Step.Note(m.id, m.text) // orphan result
            }
        }
        out += ChatItem.Steps(run, steps)
        run = mutableListOf()
    }

    for (m in messages) {
        val thinking = m.role == Role.ASSISTANT && m.status == MessageStatus.STREAMING &&
            m.text.isBlank() && m.toolCalls.isEmpty() && run.isNotEmpty()
        when {
            m.isProcess() -> run += m
            thinking -> {
                run += m
                flush()
                val last = out.last() as ChatItem.Steps
                out[out.lastIndex] = last.copy(steps = last.steps + Step.Thinking(m.id))
            }
            else -> {
                flush()
                out += ChatItem.Msg(m)
            }
        }
    }
    flush()
    // Count the closing reply into the turn's time, so "用时" matches what the user waited.
    for (i in 0 until out.lastIndex) {
        val steps = out[i] as? ChatItem.Steps ?: continue
        val next = (out[i + 1] as? ChatItem.Msg)?.message ?: continue
        if (next.role == Role.ASSISTANT) out[i] = steps.copy(replyMs = next.durationMs)
    }
    return out
}

enum class StepState { Pending, Running, Done, Failed, Cancelled, Timeout }

fun toolState(result: Message?, isRunning: Boolean, active: Boolean): StepState = when {
    result != null -> when (result.status) {
        MessageStatus.ERROR -> StepState.Failed
        MessageStatus.CANCELLED -> StepState.Cancelled
        MessageStatus.TIMEOUT -> StepState.Timeout
        else -> if (result.toolName == "run_command" && commandFailed(result.text)) StepState.Failed else StepState.Done
    }
    isRunning -> StepState.Running
    active -> StepState.Pending
    else -> StepState.Cancelled // interrupted before it ran
}

/** run_command results start with "exit_code=N（…）" or "命令超时". */
internal fun commandFailed(text: String): Boolean =
    text.startsWith("命令超时") || (text.startsWith("exit_code=") && !text.startsWith("exit_code=0"))

/** 0.4s · 3.2s · 12s · 1分05秒 */
fun formatDuration(ms: Long): String = when {
    ms < 10_000 -> "${ms / 1000}.${(ms % 1000) / 100}s"
    ms < 60_000 -> "${ms / 1000}s"
    else -> "${ms / 60_000}分${(ms % 60_000 / 1000).toString().padStart(2, '0')}秒"
}

/** 120000 → "2 分钟", 30000 → "30 秒" */
fun formatLimit(ms: Long): String =
    if (ms >= 60_000 && ms % 60_000 == 0L) "${ms / 60_000} 分钟" else "${(ms + 500) / 1000} 秒"

@Composable
fun StepsTimeline(app: AppController, chat: ChatController, item: ChatItem.Steps) {
    val tools = item.steps.filterIsInstance<Step.Tool>()
    // While a turn is live, the first unfinished tool is the one running (the
    // server only tells us exactly which when we hold the stream).
    val firstOpen = tools.firstOrNull { it.result == null }?.call?.id
    val live = chat.active && (firstOpen != null || item.steps.lastOrNull() is Step.Thinking)
    val states = tools.associate { t ->
        t.call.id to toolState(t.result, chat.running.containsKey(t.call.id) || (chat.active && t.call.id == firstOpen), chat.active)
    }

    var tick by remember { mutableIntStateOf(0) }
    LaunchedEffect(live) {
        while (live) {
            delay(200)
            tick++
        }
    }

    val totalMs = item.messages.sumOf { it.durationMs }
    var expandedByUser by remember(item.key) { mutableStateOf<Boolean?>(null) }
    val expanded = expandedByUser ?: live
    val failed = states.values.count { it == StepState.Failed || it == StepState.Timeout }

    // One Column so the pieces keep their order inside the reversed chat list.
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(18.dp))
            .border(1.dp, Color(0xFFE9E9EC), RoundedCornerShape(18.dp))
            .background(Palette.Surface)
            .animateContentSize(),
    ) {
        // Header: summary + collapse toggle.
        Row(
            Modifier.fillMaxWidth().clickable { expandedByUser = !expanded }.padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (live) {
                CircularProgressIndicator(Modifier.size(14.dp), color = Palette.Ink, strokeWidth = 1.6.dp)
            } else {
                Icon(Icons.Outlined.Schedule, null, tint = Palette.Muted, modifier = Modifier.size(16.dp))
            }
            Spacer(Modifier.width(8.dp))
            val summary = buildString {
                if (live) {
                    tick // re-read every tick so running time stays fresh
                    val runningMs = chat.running.values.maxOfOrNull { it.started.elapsedNow().inWholeMilliseconds } ?: 0
                    append("正在处理 · 第 ${tools.count { it.result != null } + 1} 步")
                    if (totalMs + runningMs > 0) append(" · ${formatDuration(totalMs + runningMs)}")
                } else {
                    append("${tools.size} 步")
                    if (totalMs > 0) append(" · 用时 ${formatDuration(totalMs + item.replyMs)}")
                    if (failed > 0) append(" · $failed 步出错")
                }
            }
            Text(summary, fontSize = 13.sp, color = if (live) Palette.Ink else Palette.Muted, modifier = Modifier.weight(1f))
            Icon(
                if (expanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                if (expanded) "收起" else "展开",
                tint = Palette.Muted,
                modifier = Modifier.size(18.dp),
            )
        }
        if (expanded) {
            Column(Modifier.padding(start = 14.dp, end = 14.dp, bottom = 10.dp)) {
                item.steps.forEachIndexed { i, step ->
                    val first = i == 0
                    val last = i == item.steps.lastIndex
                    when (step) {
                        is Step.Note -> TimelineRow(first, last, { Dot(Palette.Faint) }) {
                            Text(step.text, fontSize = 13.sp, color = Palette.Muted, maxLines = 3, overflow = TextOverflow.Ellipsis, lineHeight = 19.sp)
                        }
                        is Step.Thinking -> TimelineRow(first, last, { Spinner() }) {
                            if (chat.reconnecting) {
                                Text("网络中断，正在重新连接…", fontSize = 14.sp, color = Palette.Danger)
                            } else {
                                Text("思考下一步…", fontSize = 14.sp, color = Palette.Muted)
                            }
                        }
                        is Step.Tool -> ToolRow(app, chat, step, states.getValue(step.call.id), first, last, tick)
                    }
                }
            }
        }
    }
    // Files that ended up attached to a step message (e.g. a turn cut short).
    val files = item.messages.flatMap { it.attachments }
    if (files.isNotEmpty()) AttachmentsView(app, files)
    }
}

@Composable
private fun ToolRow(app: AppController, chat: ChatController, step: Step.Tool, state: StepState, first: Boolean, last: Boolean, tick: Int) {
    var open by remember(step.call.id) { mutableStateOf(false) }
    val result = step.result
    val icon: @Composable () -> Unit = when (state) {
        StepState.Running -> { { Spinner() } }
        StepState.Pending -> { { Dot(Color.Transparent, ring = Palette.Faint) } }
        StepState.Done -> { { Badge(Icons.Outlined.Check, Palette.Ink) } }
        StepState.Failed -> { { Badge(Icons.Outlined.Close, Palette.Danger) } }
        StepState.Timeout -> { { Badge(Icons.Outlined.Schedule, Palette.Danger) } }
        StepState.Cancelled -> { { Badge(Icons.Outlined.Stop, Palette.Muted) } }
    }
    TimelineRow(first, last, icon, Modifier.clickable(enabled = result != null) { open = !open }) {
        Column {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    toolLabel(app, step.call.name, step.call.arguments, running = false),
                    fontSize = 14.sp,
                    color = if (state == StepState.Pending || state == StepState.Cancelled) Palette.Muted else Palette.Ink,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                val time = when (state) {
                    StepState.Running -> chat.running[step.call.id]?.let { r ->
                        tick
                        val s = formatDuration(r.started.elapsedNow().inWholeMilliseconds)
                        r.limitMs?.let { "$s / 上限 ${formatLimit(it)}" } ?: s
                    }
                    StepState.Pending -> "等待中"
                    StepState.Timeout -> "已超时"
                    StepState.Cancelled -> if (result == null) "未执行" else "已停止"
                    else -> result?.durationMs?.takeIf { it >= 100 }?.let(::formatDuration)
                }
                if (time != null) {
                    Spacer(Modifier.width(8.dp))
                    Text(time, fontSize = 12.sp, color = if (state == StepState.Timeout) Palette.Danger else Palette.Muted)
                }
            }
            if (open && result != null) {
                ToolOutputBox(result.text, onCopied = { app.toast = "已复制工具输出" })
            }
        }
    }
}

/**
 * 渲染展开的工具输出：自动识别 diff（+/-/@@ 绿红高亮），并附带一键复制按钮。
 */
@Composable
private fun ToolOutputBox(rawText: String, onCopied: () -> Unit) {
    val copyToClipboard = rememberCopyToClipboard()
    var copied by remember(rawText) { mutableStateOf(false) }
    LaunchedEffect(copied) {
        if (copied) {
            delay(1500)
            copied = false
        }
    }
    val display = remember(rawText) { rawText.take(4000).ifBlank { "（无输出）" } }
    val lines = remember(display) { display.lines() }
    val looksLikeDiff = remember(lines) {
        val diffMarks = lines.count { line ->
            line.startsWith("@@") || line.startsWith("diff --git ") || line.startsWith("+++ ") || line.startsWith("--- ") ||
                (line.startsWith("+") && !line.startsWith("+++")) ||
                (line.startsWith("-") && !line.startsWith("---"))
        }
        diffMarks >= 2 && lines.any { it.startsWith("+") || it.startsWith("-") }
    }

    Column(
        Modifier
            .padding(top = 6.dp)
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(Palette.Sheet),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(Palette.CodeHeader)
                .padding(horizontal = 10.dp, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                if (looksLikeDiff) "diff 输出" else "工具输出",
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                color = Palette.Muted,
                modifier = Modifier.weight(1f),
            )
            if (rawText.isNotBlank()) {
                Row(
                    Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .clickable {
                            copyToClipboard(rawText)
                            copied = true
                            onCopied()
                        }
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        if (copied) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                        contentDescription = "复制输出",
                        tint = if (copied) Palette.Success else Palette.Muted,
                        modifier = Modifier.size(12.dp),
                    )
                    Spacer(Modifier.width(4.dp))
                    Text(
                        if (copied) "已复制" else "复制",
                        fontSize = 11.sp,
                        color = if (copied) Palette.Success else Palette.Muted,
                    )
                }
            }
        }
        SelectionContainer {
            if (looksLikeDiff) {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState())
                        .padding(vertical = 8.dp),
                ) {
                    lines.forEach { line ->
                        val (bg, fg) = when {
                            line.startsWith("+++") || line.startsWith("---") || line.startsWith("diff --git ") ->
                                Color.Transparent to Palette.Muted
                            line.startsWith("@@") ->
                                Palette.Accent.copy(alpha = 0.08f) to Palette.DiffHunkFg
                            line.startsWith("+") ->
                                Palette.DiffAddBg to Palette.DiffAddFg
                            line.startsWith("-") ->
                                Palette.DiffDelBg to Palette.DiffDelFg
                            else -> Color.Transparent to Palette.Ink
                        }
                        Text(
                            line.ifEmpty { " " },
                            fontSize = 12.sp,
                            lineHeight = 17.sp,
                            fontFamily = FontFamily.Monospace,
                            color = fg,
                            softWrap = false,
                            modifier = Modifier
                                .fillMaxWidth()
                                .background(bg)
                                .padding(horizontal = 10.dp, vertical = 1.dp),
                        )
                    }
                }
            } else {
                Text(
                    display,
                    fontSize = 12.sp,
                    lineHeight = 17.sp,
                    fontFamily = FontFamily.Monospace,
                    color = Palette.Muted,
                    modifier = Modifier.fillMaxWidth().padding(10.dp),
                )
            }
        }
    }
}

/** One timeline row: a rail (line + marker) on the left, content on the right. */
@Composable
private fun TimelineRow(
    first: Boolean,
    last: Boolean,
    marker: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val railColor = Palette.Border
    Row(modifier.fillMaxWidth().height(IntrinsicSize.Min)) {
        Box(Modifier.width(18.dp).fillMaxHeight(), contentAlignment = Alignment.TopCenter) {
            Column(Modifier.fillMaxHeight(), horizontalAlignment = Alignment.CenterHorizontally) {
                Box(Modifier.width(1.5.dp).height(7.dp).background(if (first) Color.Transparent else railColor))
                Box(Modifier.size(18.dp), contentAlignment = Alignment.Center) { marker() }
                Box(Modifier.width(1.5.dp).weight(1f).background(if (last) Color.Transparent else railColor))
            }
        }
        Spacer(Modifier.width(10.dp))
        Box(Modifier.weight(1f).padding(vertical = 7.dp)) { content() }
    }
}

@Composable
private fun Spinner() = CircularProgressIndicator(Modifier.size(13.dp), color = Palette.Ink, strokeWidth = 1.6.dp)

@Composable
private fun Dot(fill: Color, ring: Color? = null) {
    var m = Modifier.size(8.dp).clip(CircleShape).background(fill)
    if (ring != null) m = m.border(1.5.dp, ring, CircleShape)
    Box(m)
}

@Composable
private fun Badge(icon: ImageVector, tint: Color) {
    Box(
        Modifier.size(16.dp).clip(CircleShape).background(tint.copy(alpha = 0.1f)),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, null, tint = tint, modifier = Modifier.size(11.dp))
    }
}
