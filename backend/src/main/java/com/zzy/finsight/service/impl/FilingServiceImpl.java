package com.zzy.finsight.service.impl;

import com.zzy.finsight.component.filing.ClaimVerifier;
import com.zzy.finsight.component.filing.FilingQuestionEngine;
import com.zzy.finsight.dto.filing.FilingAnswer;
import com.zzy.finsight.component.filing.FilingCalculator;
import com.zzy.finsight.component.filing.FilingReconciler;
import com.zzy.finsight.dto.filing.PeriodComparison;
import com.zzy.finsight.component.filing.FilingCatalog;
import com.zzy.finsight.dto.filing.FilingVerification;
import com.zzy.finsight.service.FilingService;
import org.springframework.stereotype.Service;

import com.zzy.finsight.component.filing.AnnualSummaryExtractor;
import com.zzy.finsight.dto.filing.DocumentVerification;
import org.springframework.http.HttpStatus;
import org.springframework.web.multipart.MultipartFile;
import org.springframework.web.server.ResponseStatusException;

import java.io.IOException;
import java.util.List;
import java.util.concurrent.Semaphore;

/** 根据披露时间筛选年报，复算核验基准并逐项比对。 */
@Service
public class FilingServiceImpl implements FilingService {
    private final FilingCatalog catalog;
    private final Semaphore parsing = new Semaphore(2);

    private final FilingQuestionEngine questions;

    public FilingServiceImpl(FilingCatalog catalog, FilingQuestionEngine questions) {
        this.catalog = catalog;
        this.questions = questions;
    }

    @Override
    public List<FilingCatalog.Notice> notices() {
        return catalog.notices();
    }

    /** 未披露时连派生数值也不返回；不自动回退到其他年份。 */
    @Override
    public FilingVerification verify(FilingVerification.Request request) {
        var filing = catalog.find(request.ticker(), request.year(), request.asOfDate());
        if (filing.isEmpty()) {
            boolean listed = notices().stream().anyMatch(n -> n.ticker().equals(request.ticker()) && n.year() == request.year());
            return new FilingVerification(listed ? "NOT_DISCLOSED" : "DATA_MISSING",
                    null, null, null, List.of(), List.of());
        }
        var current = filing.get();
        var previous = catalog.find(request.ticker(), request.year() - 1, request.asOfDate());
        var facts = FilingCalculator.compute(current, previous.orElse(null));
        return new FilingVerification("READY", current.url(), current.sha256(), current.unit(),
                facts, ClaimVerifier.verify(request.text(), current, facts));
    }

    /** 优先按日期筛选，所选年报未披露时不调用本地分类器。 */
    @Override
    public FilingAnswer ask(FilingAnswer.Question q) {
        var data = verify(new FilingVerification.Request(q.ticker(), q.year(), q.asOfDate(), ""));
        if (!"READY".equals(data.state())) {
            return FilingQuestionEngine.stop(data.state(), "所选年报尚未披露或不在目录中。");
        }
        return questions.answer(q.question(), q.ticker(), q.year(), data.facts());
    }

    /** 文件始终由本服务解析，本地模型只能接触问题文本。 */
    @Override
    public FilingAnswer askDocument(MultipartFile file, String question) {
        if (question == null || question.isBlank() || question.length() > 180) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "请输入不超过 180 个字的问题");
        }
        var data = document(file, "");
        return questions.answer(question, data.ticker(), data.year(), data.facts());
    }

    @Override
    public PeriodComparison comparisonExample() {
        return catalog.comparisonExample();
    }

    /** 分别解析，任何一份失败时不返回单边的比较结果。 */
    @Override
    public PeriodComparison compareDocuments(MultipartFile first, MultipartFile second) {
        return FilingReconciler.compare(document(first, ""), document(second, ""), false);
    }

    /** 解析器与旧上传入口隔离。限制同进程的解析并发，在读取或核验异常后也归还名额。 */
    @Override
    public DocumentVerification document(MultipartFile file, String text) {
        if (file == null || file.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "请选择非空年报 PDF");
        }
        if (file.getSize() > 20L * 1024 * 1024) {
            throw new ResponseStatusException(HttpStatus.PAYLOAD_TOO_LARGE, "年报原件不能超过 20 MB");
        }
        if (text == null || text.length() > 2000) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "核验文本最多 2000 字");
        }
        if (!parsing.tryAcquire()) {
            throw new ResponseStatusException(HttpStatus.TOO_MANY_REQUESTS, "正在解析其他年报，请稍后再试");
        }
        try {
            var statement = AnnualSummaryExtractor.read(file.getBytes());
            return DocumentVerification.from(statement, text);
        } catch (IOException e) {
            throw new ResponseStatusException(HttpStatus.UNPROCESSABLE_ENTITY, "无法读取上传文件，请重新选择");
        } finally {
            parsing.release();
        }
    }
}
