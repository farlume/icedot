package dev.icedot.app

import androidx.compose.foundation.MutatePriority
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlin.coroutines.coroutineContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class ChatScrollBehaviorTest {
    @Test
    fun autoFollowsStreamingAfterAsyncSessionInitAndLocksWhenUserScrollsUp() = runBlocking(Dispatchers.Main) {
        val messages = mutableStateListOf<Pair<String, String>>()
        var activeSessionId by mutableStateOf("")
        var loading by mutableStateOf(true)

        lateinit var listStateRef: LazyListState
        lateinit var autoFollowState: State<Boolean>
        lateinit var initialScrolledState: State<Boolean>
        lateinit var scrollConnRef: NestedScrollConnection

        val scene = ImageComposeScene(width = 360, height = 400, coroutineContext = coroutineContext) {
            val botId = "bot_1"
            val listState = remember(botId) { LazyListState() }
            listStateRef = listState
            val autoFollowHolder = remember(botId) { mutableStateOf(true) }
            var autoFollow by autoFollowHolder
            autoFollowState = autoFollowHolder
            var lastUserScrollUp by remember(botId) { mutableStateOf(false) }
            var programmaticScrolling by remember(botId) { mutableStateOf(false) }
            val initialScrolledHolder = remember(botId) { mutableStateOf(false) }
            var initialScrolled by initialScrolledHolder
            initialScrolledState = initialScrolledHolder

            val scrollConnection = remember(botId) {
                object : NestedScrollConnection {
                    override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                        if (available.y > 0f && listState.canScrollBackward) {
                            lastUserScrollUp = true
                            autoFollow = false
                        } else if (available.y < 0f) {
                            lastUserScrollUp = false
                        }
                        return Offset.Zero
                    }
                }
            }
            scrollConnRef = scrollConnection

            LaunchedEffect(botId, listState) {
                snapshotFlow {
                    listOf(listState.isScrollInProgress, listState.canScrollForward, programmaticScrolling)
                }
                    .distinctUntilChanged()
                    .collect { (inProgress, canForward, programmatic) ->
                        if (programmatic) return@collect
                        if (inProgress && canForward) {
                            autoFollow = false
                        } else if (!inProgress && initialScrolled) {
                            if (shouldReengageAutoFollow(lastUserScrollUp, listState.distanceToBottomPx(), canForward)) {
                                autoFollow = true
                                lastUserScrollUp = false
                            }
                        }
                    }
            }

            LaunchedEffect(botId, activeSessionId) {
                initialScrolled = false
                snapshotFlow { loading }.first { !it }
                if (messages.isNotEmpty()) {
                    snapshotFlow { listState.layoutInfo.totalItemsCount }.first { it > 0 }
                    programmaticScrolling = true
                    try {
                        listState.scrollToItem((listState.layoutInfo.totalItemsCount - 1).coerceAtLeast(0))
                    } finally {
                        programmaticScrolling = false
                    }
                }
                autoFollow = true
                lastUserScrollUp = false
                initialScrolled = true
            }

            LaunchedEffect(botId, listState) {
                while (true) {
                    snapshotFlow {
                        autoFollow && initialScrolled && !listState.isScrollInProgress && listState.canScrollForward
                    }.first { it }
                    val total = listState.layoutInfo.totalItemsCount
                    val remaining = listState.distanceToBottomPx()
                    if (total <= 0 || remaining <= 0) {
                        withFrameNanos { }
                        continue
                    }
                    programmaticScrolling = true
                    try {
                        val step = autoFollowScrollStepPx(remaining)
                        if (step == null) {
                            listState.scrollToItem(total - 1)
                        } else if (step > 0f) {
                            val consumed = listState.scrollBy(step)
                            if (consumed < 0.5f && listState.canScrollForward) {
                                listState.scrollToItem(total - 1)
                            }
                        }
                    } catch (_: CancellationException) {
                        coroutineContext.ensureActive()
                        autoFollow = false
                    } finally {
                        programmaticScrolling = false
                    }
                    withFrameNanos { }
                }
            }

            Box(Modifier.fillMaxSize().nestedScroll(scrollConnection)) {
                LazyColumn(
                    state = listState,
                    reverseLayout = false,
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    items(messages, key = { it.first }) { (_, text) ->
                        Text(text, modifier = Modifier.fillMaxWidth())
                    }
                    if (messages.isNotEmpty()) {
                        item(key = "bottom_anchor") { Spacer(Modifier.height(1.dp)) }
                    }
                }
            }
        }

        try {
            var nowNs = 0L
            fun pump(frames: Int = 5) {
                repeat(frames) {
                    nowNs += 16_666_667L
                    scene.render(nowNs)
                }
            }

            // 1. Async activeSessionId resolution + message load (exact regression case!)
            pump(2)
            activeSessionId = "sess_loaded"
            pump(2)
            for (i in 1..20) {
                messages += "m_$i" to "历史消息 #$i\n第二行内容"
            }
            loading = false
            pump(10)

            assertTrue(initialScrolledState.value, "initialScrolled should be true after async activeSessionId + loading=false")
            assertTrue(autoFollowState.value, "autoFollow should be active at bottom")
            assertFalse(listStateRef.canScrollForward, "initial open should land at bottom")

            // 2. Streaming growth on latest message MUST auto-scroll smoothly down to bottom!
            messages += "stream_1" to "开始流式回答"
            pump(10)
            assertFalse(listStateRef.canScrollForward, "new streaming bubble should auto-scroll into view")

            val sb = StringBuilder("开始流式回答")
            repeat(25) { line ->
                sb.append("\n第 ${line + 1} 行流式新增内容，用于撑高消息气泡高度并触发自动下滑。")
                messages[messages.lastIndex] = "stream_1" to sb.toString()
                pump(4)
            }
            pump(20)
            assertTrue(autoFollowState.value, "autoFollow should stay enabled while streaming at bottom")
            assertFalse(
                listStateRef.canScrollForward,
                "streaming growth must auto-scroll all the way to bottom (remaining=${listStateRef.distanceToBottomPx()})",
            )

            // 3. User scrolls UP to read earlier content (nestedScroll + UserInput scroll): MUST disengage and hold 0px drift!
            scrollConnRef.onPreScroll(Offset(0f, 180f), NestedScrollSource.UserInput)
            listStateRef.scroll(MutatePriority.UserInput) { scrollBy(-260f) }
            pump(6)

            assertFalse(autoFollowState.value, "user scrolling up must immediately disengage autoFollow")
            assertTrue(listStateRef.canScrollForward, "viewport must now be above bottom")

            val lockedIndex = listStateRef.firstVisibleItemIndex
            val lockedOffset = listStateRef.firstVisibleItemScrollOffset

            // Stream 20 more lines below while user reads above: viewport MUST NOT drift by even 1 pixel!
            repeat(20) { extra ->
                sb.append("\n用户看上面时继续流式输出的新行 #$extra")
                messages[messages.lastIndex] = "stream_1" to sb.toString()
                pump(3)
            }
            assertFalse(autoFollowState.value, "autoFollow must remain off while user reads above")
            assertEquals(lockedIndex, listStateRef.firstVisibleItemIndex, "reading index must not drift while streaming below")
            assertEquals(lockedOffset, listStateRef.firstVisibleItemScrollOffset, "reading pixel offset must not drift while streaming below")

            // 4. User scrolls back down to bottom: autoFollow re-engages and resumes tracking new lines!
            scrollConnRef.onPreScroll(Offset(0f, -180f), NestedScrollSource.UserInput)
            listStateRef.scroll(MutatePriority.UserInput) { scrollBy(5000f) }
            pump(8)
            assertFalse(listStateRef.canScrollForward, "scrolled back to bottom")
            assertTrue(autoFollowState.value, "reaching bottom should re-engage autoFollow")

            repeat(10) { more ->
                sb.append("\n回底后继续输出 #$more")
                messages[messages.lastIndex] = "stream_1" to sb.toString()
                pump(4)
            }
            pump(20)
            assertFalse(
                listStateRef.canScrollForward,
                "autoFollow must track bottom again after user returned to bottom",
            )
        } finally {
            scene.close()
        }
    }
}
