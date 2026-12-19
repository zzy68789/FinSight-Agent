package com.zzy.finsight.controller;

import com.zzy.finsight.component.filing.FilingCatalog;
import com.zzy.finsight.dto.ApiResponse;
import com.zzy.finsight.dto.filing.FilingVerification;
import com.zzy.finsight.dto.filing.FilingAnswer;
import com.zzy.finsight.dto.filing.DocumentVerification;
import com.zzy.finsight.dto.filing.PeriodComparison;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.util.MultiValueMap;
import org.springframework.web.multipart.MultipartFile;
import org.springframework.web.server.ResponseStatusException;
import com.zzy.finsight.service.FilingService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.*;

import java.util.List;

/** 公开目录只读，上传件需登录。核验不访问研究任务、用户知识库和模型。 */
@RestController
@RequestMapping("/api/filings")
public class FilingController {
    private final FilingService service;

    public FilingController(FilingService service) {
        this.service = service;
    }

    /** 列出可选公司、年度和披露日期。 */
    @GetMapping
    public ApiResponse<List<FilingCatalog.Notice>> list() {
        return ApiResponse.success(service.notices());
    }

    /** 以所选截止日为界复算财务数字并核验用户输入。 */
    @PostMapping("/verify")
    public ApiResponse<FilingVerification> verify(@Valid @RequestBody FilingVerification.Request request) {
        return ApiResponse.success(service.verify(request));
    }

    /** 确认截止日可见后只在所选的公开年报上问答。 */
    @PostMapping("/ask")
    public ApiResponse<FilingAnswer> ask(@Valid @RequestBody FilingAnswer.Question question) {
        return ApiResponse.success(service.ask(question));
    }

    /** 上传文件仅供当前请求复算，提问不会触发写入用户知识库。 */
    @PostMapping(value = "/document/ask", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ApiResponse<FilingAnswer> askDocument(@RequestParam MultiValueMap<String, MultipartFile> files,
                                                @RequestParam String question) {
        return ApiResponse.success(service.askDocument(single(files), question));
    }

    /** 只接收单个年报原件，核验范围限定在本次请求。 */
    @PostMapping(value = "/document/verify", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ApiResponse<DocumentVerification> document(@RequestParam MultiValueMap<String, MultipartFile> files,
                                                     @RequestParam(defaultValue = "") String text) {
        // 浏览器提交表单时会把换行编码成 CRLF，编辑器按 LF 计算选择区间，必须在限长和定位前还原。
        String normalized = text.replace("\r\n", "\n").replace('\r', '\n');
        return ApiResponse.success(service.document(single(files), normalized));
    }

    /** 读取固定跨期案例，不接收证券或文件参数。 */
    @GetMapping("/reconciliation/example")
    public ApiResponse<PeriodComparison> example() {
        return ApiResponse.success(service.comparisonExample());
    }

    /** 只收取两个同名文件，先解析，再由服务端识别时间顺序和比较口径。 */
    @PostMapping(value = "/document/compare", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ApiResponse<PeriodComparison> compare(@RequestParam MultiValueMap<String, MultipartFile> files) {
        var pair = files.get("files");
        if (files.size() != 1 || pair == null || pair.size() != 2) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "请提供两份年报 PDF");
        }
        return ApiResponse.success(service.compareDocuments(pair.get(0), pair.get(1)));
    }

    /** 单文件解析器不允许额外文件字段和同名多文件。 */
    private MultipartFile single(MultiValueMap<String, MultipartFile> files) {
        if (files.size() != 1 || files.get("file") == null || files.get("file").size() != 1) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "每次请选择一份年报 PDF");
        }
        return files.getFirst("file");
    }
}
