package com.zzy.finsight.service;

import com.zzy.finsight.component.filing.FilingCatalog.Notice;
import com.zzy.finsight.dto.filing.FilingVerification;
import com.zzy.finsight.dto.filing.FilingAnswer;
import com.zzy.finsight.dto.filing.PeriodComparison;

import com.zzy.finsight.dto.filing.DocumentVerification;
import org.springframework.web.multipart.MultipartFile;

import java.util.List;

/** 公开年报选择和无状态的数字核验。 */
public interface FilingService {
    /** 列出具有明确披露日的公开年报。 */
    List<Notice> notices();

    /** 按披露日、年度和代码核对公开摘录。 */
    FilingVerification verify(FilingVerification.Request request);

    /** 只在所选公开年报的可见范围内回答。 */
    FilingAnswer ask(FilingAnswer.Question question);

    /** 单次解析上传件并回答，无文件缓存。 */
    FilingAnswer askDocument(MultipartFile file, String question);

    /** 公开示例只展示两份已核验的年报摘录。 */
    PeriodComparison comparisonExample();

    /** 证券和期间从原件识别，拒绝所有客户端自行指定的金额基准。 */
    PeriodComparison compareDocuments(MultipartFile first, MultipartFile second);

    /** 从单份上传件核对原表数字，不修改知识库。 */
    DocumentVerification document(MultipartFile file, String text);
}
