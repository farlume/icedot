package dev.icedot.shared

import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import io.ktor.utils.io.ByteReadChannel
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs

class ApiErrorTest {
    @Test
    fun parsesContractErrorBody() {
        val e = parseApiError(409, """{"error":{"code":"default_bot","message":"cannot delete"}}""")
        assertEquals(ErrorCode.DEFAULT_BOT, e.code)
        assertEquals("cannot delete", e.message)
        assertEquals(409, e.status)
    }

    @Test
    fun fallsBackToStatusWhenBodyIsNotContract() {
        assertEquals(ErrorCode.UNAUTHORIZED, parseApiError(401, "nope").code)
        assertEquals(ErrorCode.TOO_MANY_ATTEMPTS, parseApiError(429, "").code)
        assertEquals(ErrorCode.INTERNAL, parseApiError(502, "<html>").code)
    }

    private fun api(status: HttpStatusCode, body: String, contentType: String = "application/json") =
        IcedotApi(
            "http://test/",
            token = "t",
            client = HttpClient(MockEngine { request ->
                assertEquals("Bearer t", request.headers[HttpHeaders.Authorization])
                respond(ByteReadChannel(body), status, headersOf(HttpHeaders.ContentType, contentType))
            }),
        )

    @Test
    fun httpErrorsBecomeApiException() = runTest {
        val e = assertFailsWith<ApiException> {
            api(HttpStatusCode.Conflict, """{"error":{"code":"default_bot","message":"x"}}""").deleteBot("b_1")
        }
        assertEquals(ErrorCode.DEFAULT_BOT, e.code)
    }

    @Test
    fun sendStreamsDecodedEvents() = runTest {
        val body = "event: user_message\ndata: {\"message\":{\"id\":\"m_1\",\"role\":\"user\",\"text\":\"hi\"}}\n\n" +
            ": ping\n\n" +
            "event: text_delta\ndata: {\"message_id\":\"m_2\",\"delta\":\"yo\"}\n\n" +
            "event: done\ndata: {}\n\n"
        val events = api(HttpStatusCode.OK, body, "text/event-stream").send("b_1", "hi").toList()
        assertEquals(3, events.size)
        assertIs<StreamEvent.UserMessage>(events[0])
        assertEquals(StreamEvent.TextDelta("m_2", "yo"), events[1])
        assertEquals(StreamEvent.Done, events[2])
    }

    @Test
    fun sendBusyThrowsBeforeStreaming() = runTest {
        val e = assertFailsWith<ApiException> {
            api(HttpStatusCode.Conflict, """{"error":{"code":"bot_busy","message":"busy"}}""").send("b_1", "hi").toList()
        }
        assertEquals(ErrorCode.BOT_BUSY, e.code)
    }

    @Test
    fun fileUrlAppendsToken() {
        val a = IcedotApi("http://h:8080/", token = "a b")
        assertEquals("http://h:8080/api/files/f_1?access_token=a%20b", a.fileUrl(Attachment("f_1", url = "/api/files/f_1")))
    }
}
