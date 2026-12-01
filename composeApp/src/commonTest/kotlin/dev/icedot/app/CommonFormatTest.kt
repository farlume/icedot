package dev.icedot.app

import kotlin.test.Test
import kotlin.test.assertEquals

class CommonFormatTest {
    @Test
    fun cleanVersionStripsToolNamesAndParentheses() {
        assertEquals("2.1.332", cleanVersionLabel("2.1.332 (Claude Code)"))
        assertEquals("0.114.0", cleanVersionLabel("codex-cli 0.114.0"))
        assertEquals("0.56.2", cleanVersionLabel("v0.56.2"))
        assertEquals("", cleanVersionLabel("   "))
    }

    @Test
    fun shortModelLabelTrimsPrefixesAndDates() {
        assertEquals("默认模型", shortModelLabel("default"))
        assertEquals("sonnet-4-6[1m]", shortModelLabel("claude-sonnet-4-6[1m]"))
        assertEquals("opus-4-6", shortModelLabel("anthropic/claude-opus-4-6-20260101"))
        assertEquals("gpt-5.4", shortModelLabel("openai/gpt-5.4"))
        assertEquals("", shortModelLabel(""))
    }

    @Test
    fun relativeTimeLabelHandlesInvalidAndOldDates() {
        assertEquals("", relativeTimeLabel(null))
        assertEquals("", relativeTimeLabel(""))
        assertEquals("", relativeTimeLabel("not-a-date"))
        assertEquals("01-15", relativeTimeLabel("2020-01-15T08:30:00Z"))
    }
}
