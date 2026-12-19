package com.zzy.finsight.service;

import com.zzy.finsight.component.review.AnnualReportAudit;

/** 只读复核已归档年报的编辑副本。 */
public interface AnnualDraftService {
    /** 使用当前用户任务的冻结快照复算，不更改正式报告与审查状态。 */
    AnnualReportAudit.Result check(long ownerId, long taskId, String markdown);
}
