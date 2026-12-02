package dev.icedot.app

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class StreamingTextTest {
    @Test
    fun revealsSteadySmallDeltasSmoothly() {
        val pacer = SmoothTextPacer()
        val target = "你好，世界！这是一段测试文本。"
        var shown = 0
        val steps = mutableListOf<Int>()
        // 60 fps frames
        repeat(60) {
            if (shown < target.length) {
                shown = pacer.step(target, shown, dtSeconds = 1.0 / 60.0, draining = false)
                steps += shown
            }
        }
        assertEquals(target.length, shown)
        // First frame immediately starts revealing (> 0) and does not dump all at once
        assertTrue(steps.first() in 1..3, "first frame revealed ${steps.first()}")
        assertTrue(steps.size >= 8, "expected smooth multi-frame reveal, got ${steps.size} frames")
    }

    @Test
    fun adaptsSpeedForLargeBurstChunkWithoutStallingOrDumping() {
        val pacer = SmoothTextPacer()
        val burst = "a".repeat(240)
        var shown = 0
        // Simulate 25 frames (~416ms at 60fps, matching a 400ms bursty model gap)
        val perFrameDelta = mutableListOf<Int>()
        repeat(25) {
            val next = pacer.step(burst, shown, dtSeconds = 1.0 / 60.0, draining = false)
            perFrameDelta += (next - shown)
            shown = next
        }
        // Every frame should make steady progress, and most of the 240 chars should be revealed
        assertTrue(perFrameDelta.all { it > 0 }, "expected progress every frame: $perFrameDelta")
        assertTrue(shown in 150..239, "expected progressive catch-up in 416ms, got $shown / 240")
    }

    @Test
    fun drainingFinishesRemainingTailPromptly() {
        val pacer = SmoothTextPacer()
        val target = "x".repeat(300)
        var shown = 0
        var frames = 0
        while (shown < target.length && frames < 60) {
            shown = pacer.step(target, shown, dtSeconds = 1.0 / 60.0, draining = true)
            frames++
        }
        assertEquals(target.length, shown)
        assertTrue(frames in 10..45, "expected fast smooth drain in 0.16..0.75s, got $frames frames")
    }

    @Test
    fun neverSplitsUtf16SurrogatePairs() {
        val pacer = SmoothTextPacer(minCharsPerSecond = 60.0)
        val emojis = "😀🎉🚀🔥✨" // each emoji is 2 UTF-16 code units
        var shown = 0
        while (shown < emojis.length) {
            shown = pacer.step(emojis, shown, dtSeconds = 1.0 / 60.0, draining = false)
            if (shown < emojis.length) {
                assertTrue(!emojis[shown].isLowSurrogate(), "split surrogate pair at index $shown")
            }
        }
        assertEquals(emojis.length, shown)
    }

    @Test
    fun resumeRevealedLengthSkipsStaleBacklogOnReentry() {
        val longText = "z".repeat(500)
        // Completed message with large unseen backlog snaps immediately
        assertEquals(500, resumeRevealedLength(longText, savedLength = 100, streaming = false))
        // Completed message with small tail finishes smoothly
        assertEquals(420, resumeRevealedLength(longText, savedLength = 420, streaming = false))
        // Still-streaming message with huge backlog jumps close to the live tail
        assertEquals(440, resumeRevealedLength(longText, savedLength = 50, streaming = true))
        // Still-streaming message with normal backlog continues smoothly
        assertEquals(350, resumeRevealedLength(longText, savedLength = 350, streaming = true))
    }

    @Test
    fun autoFollowStepEasesSmallGrowthAndSnapsLargeJumps() {
        assertEquals(0f, autoFollowScrollStepPx(0))
        // Small growth (~26px line wrap) eases smoothly instead of zero or jumping past remaining
        val small = autoFollowScrollStepPx(26)
        assertTrue(small != null && small in 12f..26f, "expected smooth step for 26px, got $small")
        // Tiny tail (<14px) finishes exactly without overshooting
        assertEquals(8f, autoFollowScrollStepPx(8))
        // Large jump (>600px, e.g. big code block or keyboard resize) signals snap
        assertEquals(null, autoFollowScrollStepPx(800))
    }

    @Test
    fun reengageAutoFollowRespectsScrollDirection() {
        // Literally at 0px bottom always re-engages
        assertTrue(shouldReengageAutoFollow(lastUserScrollUp = true, distanceToBottomPx = 0, canScrollForward = false))
        // User scrolled UP by even 16px: MUST NOT re-engage
        assertTrue(!shouldReengageAutoFollow(lastUserScrollUp = true, distanceToBottomPx = 16, canScrollForward = true))
        // User scrolled DOWN back to bottom while new lines arrive (within tolerance): re-engages
        assertTrue(shouldReengageAutoFollow(lastUserScrollUp = false, distanceToBottomPx = 40, canScrollForward = true))
        // User scrolled DOWN slightly but still far above bottom: stays unlocked
        assertTrue(!shouldReengageAutoFollow(lastUserScrollUp = false, distanceToBottomPx = 200, canScrollForward = true))
    }
}
