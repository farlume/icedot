package dev.icedot.app

/**
 * Adaptive frame-paced text revealer for streaming assistant messages.
 *
 * Smooths out bursty/paragraph-sized LLM chunks (e.g. reasoning models, proxies,
 * or Codex `agent_message` blocks) into continuous display-rate output without
 * falling behind on large bursts.
 */
internal class SmoothTextPacer(
    private val minCharsPerSecond: Double = 48.0,
    private val drainingMinCharsPerSecond: Double = 96.0,
    private val streamingCatchUpSeconds: Double = 0.28,
    private val drainingCatchUpSeconds: Double = 0.16,
    private val fastBacklogThreshold: Int = 1200,
    private val fastCatchUpSeconds: Double = 0.14,
) {
    private var fractional: Double = 0.0

    fun reset() {
        fractional = 0.0
    }

    /**
     * Advances [currentLength] toward [target].length for one frame of [dtSeconds].
     * Always returns an index on a valid UTF-16 code point boundary in `0..target.length`.
     */
    fun step(
        target: String,
        currentLength: Int,
        dtSeconds: Double,
        draining: Boolean,
    ): Int {
        val targetLen = target.length
        val current = currentLength.coerceIn(0, targetLen)
        if (current >= targetLen) {
            fractional = 0.0
            return targetLen
        }
        val clampedDt = dtSeconds.coerceIn(0.0, 0.05)
        if (clampedDt <= 0.0) return current

        val backlog = targetLen - current
        val minRate = if (draining) drainingMinCharsPerSecond else minCharsPerSecond
        val catchUp = when {
            draining -> drainingCatchUpSeconds
            backlog >= fastBacklogThreshold -> fastCatchUpSeconds
            else -> streamingCatchUpSeconds
        }
        val charsPerSec = maxOf(minRate, backlog.toDouble() / catchUp)
        fractional += charsPerSec * clampedDt
        var advance = fractional.toInt()
        if (advance <= 0 && current == 0) {
            // Reveal the first character immediately rather than waiting an extra frame.
            advance = 1
            fractional = 0.0
        } else {
            if (advance <= 0) return current
            fractional -= advance
        }

        val next = alignUtf16Boundary(target, (current + advance).coerceAtMost(targetLen))
        if (next >= targetLen) {
            fractional = 0.0
        }
        return next
    }
}

/**
 * Ensures [index] never splits a UTF-16 surrogate pair (e.g. emoji or non-BMP CJK).
 */
internal fun alignUtf16Boundary(text: String, index: Int): Int {
    val clamped = index.coerceIn(0, text.length)
    if (clamped in 1 until text.length &&
        text[clamped - 1].isHighSurrogate() &&
        text[clamped].isLowSurrogate()
    ) {
        return clamped + 1
    }
    return clamped
}

/**
 * Computes the starting revealed length when a message bubble enters composition
 * (for example, scrolling back down to a message that kept streaming off-screen).
 */
internal fun resumeRevealedLength(
    text: String,
    savedLength: Int,
    streaming: Boolean,
): Int {
    val targetLen = text.length
    val saved = alignUtf16Boundary(text, savedLength)
    val backlog = targetLen - saved
    return when {
        backlog <= 0 -> targetLen
        !streaming && backlog > 160 -> targetLen
        streaming && backlog > 260 -> alignUtf16Boundary(text, targetLen - 60)
        else -> saved
    }
}

/**
 * Computes per-frame smooth scroll increment (in pixels) while auto-following
 * streaming content. Returns `null` when far enough that an immediate snap is better.
 */
internal fun autoFollowScrollStepPx(remainingPx: Int): Float? {
    if (remainingPx <= 0) return 0f
    if (remainingPx > 600) return null
    return (remainingPx * 0.35f).coerceAtLeast(minOf(remainingPx.toFloat(), 14f))
}

/**
 * Industry-standard sticky-bottom re-engagement rule once a user scroll settles:
 * - If the user scrolled DOWN toward the bottom, re-latch within [bottomSnapTolerancePx]
 *   so arriving lines during a downward fling don't leave them stranded just above bottom.
 * - If the user scrolled UP to read history, never re-latch unless literally at 0px bottom.
 */
internal fun shouldReengageAutoFollow(
    lastUserScrollUp: Boolean,
    distanceToBottomPx: Int,
    canScrollForward: Boolean,
    bottomSnapTolerancePx: Int = 64,
): Boolean {
    if (!canScrollForward || distanceToBottomPx <= 0) return true
    return !lastUserScrollUp && distanceToBottomPx <= bottomSnapTolerancePx
}
