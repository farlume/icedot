package dev.icedot.shared

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** 稳定错误码，客户端只按 code 分支。 */
object ErrorCode {
    const val INVALID_REQUEST = "invalid_request"
    const val UNAUTHORIZED = "unauthorized"
    const val INVALID_CREDENTIALS = "invalid_credentials"
    const val USERNAME_TAKEN = "username_taken"
    const val NOT_FOUND = "not_found"
    const val DEFAULT_BOT = "default_bot"
    const val BOT_BUSY = "bot_busy"
    const val TOO_LARGE = "too_large"
    const val UNSUPPORTED_MEDIA = "unsupported_media"
    const val INTERNAL = "internal"
    const val TOO_MANY_ATTEMPTS = "too_many_attempts"
    const val INVITE_REQUIRED = "invite_required"
    const val INVALID_INVITE = "invalid_invite"
    const val REGISTRATION_CLOSED = "registration_closed"
    const val QUOTA_EXCEEDED = "quota_exceeded"
    /** 客户端本地：网络不可达等。 */
    const val NETWORK = "network"
}

class ApiException(
    val code: String,
    override val message: String,
    val status: Int = 0,
) : Exception(message)

@Serializable
internal data class ErrorEnvelope(val error: ErrorBody? = null)

@Serializable
internal data class ErrorBody(val code: String = "", val message: String = "")

private val errorJson = Json { ignoreUnknownKeys = true }

/** 把非 2xx 响应体解析成 [ApiException]；响应体不是约定格式时按状态码兜底。 */
fun parseApiError(status: Int, body: String): ApiException {
    val parsed = runCatching { errorJson.decodeFromString(ErrorEnvelope.serializer(), body).error }.getOrNull()
    if (parsed != null && parsed.code.isNotBlank()) {
        return ApiException(parsed.code, parsed.message.ifBlank { parsed.code }, status)
    }
    val code = when (status) {
        400 -> ErrorCode.INVALID_REQUEST
        401 -> ErrorCode.UNAUTHORIZED
        404 -> ErrorCode.NOT_FOUND
        413 -> ErrorCode.TOO_LARGE
        415 -> ErrorCode.UNSUPPORTED_MEDIA
        429 -> ErrorCode.TOO_MANY_ATTEMPTS
        else -> ErrorCode.INTERNAL
    }
    return ApiException(code, "HTTP $status", status)
}

/** 面向用户的中文提示。 */
fun ApiException.userMessage(): String = when (code) {
    ErrorCode.INVALID_CREDENTIALS -> "用户名或密码错误"
    ErrorCode.USERNAME_TAKEN -> "用户名已被占用"
    ErrorCode.UNAUTHORIZED -> "登录已失效，请重新登录"
    ErrorCode.DEFAULT_BOT -> "默认 Bot 不能删除"
    ErrorCode.BOT_BUSY -> "它还在回复上一条消息"
    ErrorCode.TOO_LARGE -> "文件太大（上限 10MB）"
    ErrorCode.UNSUPPORTED_MEDIA -> "只支持 PNG、JPEG、WebP、GIF 图片"
    ErrorCode.NOT_FOUND -> "内容不存在"
    ErrorCode.NETWORK -> "无法连接服务器"
    ErrorCode.TOO_MANY_ATTEMPTS -> "尝试次数过多，请稍后再试"
    ErrorCode.INVITE_REQUIRED -> "需要邀请码才能注册"
    ErrorCode.INVALID_INVITE -> "邀请码无效、已用完或已过期"
    ErrorCode.REGISTRATION_CLOSED -> "这台服务器暂不开放注册"
    ErrorCode.INVALID_REQUEST, ErrorCode.QUOTA_EXCEEDED -> message
    else -> "出错了：$message"
}
