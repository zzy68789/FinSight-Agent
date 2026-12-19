package com.zzy.finsight.controller;

import com.zzy.finsight.auth.UserContext;
import com.zzy.finsight.component.review.AnnualReportAudit;
import com.zzy.finsight.dto.ApiResponse;
import com.zzy.finsight.dto.filing.AnnualDraft;
import com.zzy.finsight.service.AnnualDraftService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/** 提供年报模板的逐行数字、口径和引用核验。 */
@RestController
public class AnnualDraftController {
    private final AnnualDraftService drafts;
    private final UserContext users;

    public AnnualDraftController(AnnualDraftService drafts, UserContext users) {
        this.drafts = drafts;
        this.users = users;
    }

    /** 副本仅做数字和引用对照，不能通过本接口提交正式报告或更新原审查结果。 */
    @PostMapping("/api/research-runs/{taskId}/check-draft")
    public ApiResponse<AnnualReportAudit.Result> check(@PathVariable long taskId,
                                                        @Valid @RequestBody AnnualDraft draft) {
        return ApiResponse.success(drafts.check(users.currentUserId(), taskId, draft.markdown()));
    }
}
