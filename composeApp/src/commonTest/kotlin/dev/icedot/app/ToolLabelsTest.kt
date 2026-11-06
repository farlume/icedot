package dev.icedot.app

import kotlin.test.Test
import kotlin.test.assertEquals

class ToolLabelsTest {
    @Test
    fun commandSummarySkipsSetup() {
        assertEquals("md2pdf.py", commandSummary("cd /workspace && python /skills/pdf/scripts/md2pdf.py a.md b.pdf"))
        assertEquals("soffice", commandSummary("cd /workspace && mkdir -p out && soffice --headless --convert-to pdf x.pptx"))
        assertEquals("pdftotext", commandSummary("pdftotext -layout a.pdf - | head -60"))
        assertEquals("ls", commandSummary("ls"))
    }
}
