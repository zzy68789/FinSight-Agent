package com.zzy.finsight.service.impl;

import com.zzy.finsight.component.review.AnnualReportAudit;
import com.zzy.finsight.domain.ResearchNotFoundException;
import com.zzy.finsight.mapper.FinancialSnapshotMapper;
import com.zzy.finsight.service.AnnualDraftService;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ResponseStatusException;

/** 根据报告归属、删除状态和任务关联获取唯一可信快照。 */
@Service
public class AnnualDraftServiceImpl implements AnnualDraftService {
    private final FinancialSnapshotMapper snapshots;

    public AnnualDraftServiceImpl(FinancialSnapshotMapper snapshots) {
        this.snapshots = snapshots;
    }

    /** 限制草稿行数，拒绝高成本或非报告格式的请求。 */
    @Override
    public AnnualReportAudit.Result check(long ownerId, long taskId, String markdown) {
        var saved = snapshots.findFrozenFiling(ownerId, taskId)
                .orElseThrow(() -> new ResearchNotFoundException("未找到可复核的年报快照"));
        if (markdown.lines().limit(501).count() > 500) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "副本最多支持 500 行");
        }
        return AnnualReportAudit.replay(markdown, saved.snapshot());
    }
}
