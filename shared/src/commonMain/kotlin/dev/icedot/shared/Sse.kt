package dev.icedot.shared

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

data class SseEvent(val event: String, val data: String)

/**
 * 增量 SSE 解析器：逐行喂入，遇到空行时产出一个事件。
 * 忽略以 ':' 开头的注释（服务端 ping）。
 */
class SseParser {
    private var event: String? = null
    private val data = StringBuilder()
    private var hasData = false

    fun feed(rawLine: String): SseEvent? {
        val line = rawLine.removeSuffix("\r")
        if (line.isEmpty()) return flush()
        if (line.startsWith(":")) return null
        val colon = line.indexOf(':')
        val field = if (colon == -1) line else line.substring(0, colon)
        var value = if (colon == -1) "" else line.substring(colon + 1)
        if (value.startsWith(" ")) value = value.substring(1)
        when (field) {
            "event" -> event = value
            "data" -> {
                if (hasData) data.append('\n')
                data.append(value)
                hasData = true
            }
        }
        return null
    }

    /** 流结束时调用，产出未以空行结尾的最后一个事件。 */
    fun flush(): SseEvent? {
        if (!hasData && event == null) return null
        val result = SseEvent(event ?: "message", data.toString())
        event = null
        data.clear()
        hasData = false
        return result
    }
}

sealed interface StreamEvent {
    data class UserMessage(val message: Message) : StreamEvent
    data class AssistantStart(val message: Message) : StreamEvent
    data class TextDelta(val messageId: String, val delta: String) : StreamEvent
    data class ToolCallEvent(val messageId: String, val toolCall: ToolCall) : StreamEvent
    /** A tool began running; [limitMs] is its own time limit, when it has one. */
    data class ToolStart(val messageId: String, val toolCallId: String, val limitMs: Long?) : StreamEvent
    data class AssistantEnd(val message: Message) : StreamEvent
    data class ToolResult(val message: Message) : StreamEvent
    data class Error(val code: String, val message: String) : StreamEvent
    data object Done : StreamEvent
}

@Serializable
internal data class MessageEnvelope(val message: Message)

@Serializable
internal data class DeltaPayload(@SerialName("message_id") val messageId: String, val delta: String = "")

@Serializable
internal data class ToolCallPayload(@SerialName("message_id") val messageId: String, @SerialName("tool_call") val toolCall: ToolCall)

@Serializable
internal data class ToolStartPayload(
    @SerialName("message_id") val messageId: String,
    @SerialName("tool_call_id") val toolCallId: String,
    @SerialName("limit_ms") val limitMs: Long? = null,
)

@Serializable
internal data class ErrorPayload(val code: String = ErrorCode.INTERNAL, val message: String = "")

/** 把 SSE 事件解码成业务事件；未知事件返回 null，以便服务端向前兼容地新增事件。 */
fun decodeStreamEvent(event: SseEvent, json: Json = IcedotJson): StreamEvent? = when (event.event) {
    "user_message" -> StreamEvent.UserMessage(json.decodeFromString(MessageEnvelope.serializer(), event.data).message)
    "assistant_start" -> StreamEvent.AssistantStart(json.decodeFromString(MessageEnvelope.serializer(), event.data).message)
    "text_delta" -> json.decodeFromString(DeltaPayload.serializer(), event.data).let { StreamEvent.TextDelta(it.messageId, it.delta) }
    "tool_call" -> json.decodeFromString(ToolCallPayload.serializer(), event.data).let { StreamEvent.ToolCallEvent(it.messageId, it.toolCall) }
    "tool_start" -> json.decodeFromString(ToolStartPayload.serializer(), event.data).let { StreamEvent.ToolStart(it.messageId, it.toolCallId, it.limitMs) }
    "assistant_end" -> StreamEvent.AssistantEnd(json.decodeFromString(MessageEnvelope.serializer(), event.data).message)
    "tool_result" -> StreamEvent.ToolResult(json.decodeFromString(MessageEnvelope.serializer(), event.data).message)
    "error" -> json.decodeFromString(ErrorPayload.serializer(), event.data).let { StreamEvent.Error(it.code, it.message) }
    "done" -> StreamEvent.Done
    else -> null
}

val IcedotJson = Json {
    ignoreUnknownKeys = true
    explicitNulls = false
    encodeDefaults = true
}
