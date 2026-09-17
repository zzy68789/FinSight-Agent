package com.zzy.finsight.service.impl;

import com.zzy.finsight.domain.ReportRecord;
import com.zzy.finsight.mapper.ReportMapper;
import org.junit.jupiter.api.Test;

import java.time.LocalDateTime;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class ReportServiceImplTest {

    @Test
    void returnsLatestThreadPassReportExcludingCurrentTask() {
        ReportMapper mapper = mock(ReportMapper.class);
        ReportRecord currentTaskReport = record(2L, 11L, 3);
        ReportRecord earlierReport = record(1L, 10L, 2);
        when(mapper.findReportsByThread(7L, "thread-1")).thenReturn(List.of(currentTaskReport, earlierReport));
        ReportServiceImpl service = new ReportServiceImpl(mapper);

        assertThat(service.findLatestThreadPassReport(7L, "thread-1", 11L))
                .contains(earlierReport);
        assertThat(service.findLatestThreadPassReport(7L, "thread-1", 10L))
                .contains(currentTaskReport);
        assertThat(service.findLatestThreadPassReport(7L, " ", 11L)).isEmpty();
        assertThat(service.findLatestThreadPassReport(7L, null, 11L)).isEmpty();
    }

    private ReportRecord record(long id, long taskId, int version) {
        return new ReportRecord(
                id,
                taskId,
                "thread-1",
                "# 报告\n\n仅作研究辅助，不构成投资建议",
                version,
                "PASS",
                "",
                LocalDateTime.of(2026, 9, 1, 10, 0),
                false,
                null
        );
    }
}
