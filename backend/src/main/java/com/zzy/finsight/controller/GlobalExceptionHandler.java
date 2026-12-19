package com.zzy.finsight.controller;

import com.zzy.finsight.domain.ResearchNotFoundException;
import com.zzy.finsight.dto.ApiResponse;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.server.ResponseStatusException;
import org.springframework.web.multipart.MaxUploadSizeExceededException;

/**
 * 统一转换控制器抛出的业务异常。
 */
@RestControllerAdvice
public class GlobalExceptionHandler {
    /** 缺失和无权访问使用相同响应，避免返回服务内部异常。 */
    @ExceptionHandler(ResearchNotFoundException.class)
    public ResponseEntity<ApiResponse<Void>> handleResearchNotFound(ResearchNotFoundException exception) {
        return ResponseEntity.status(404).body(ApiResponse.error(404, exception.getMessage()));
    }

    /** 保持与上传页面一致的体积限制提示。 */
    @ExceptionHandler(MaxUploadSizeExceededException.class)
    public ResponseEntity<ApiResponse<Void>> handleLargeUpload() {
        return ResponseEntity.status(413).body(ApiResponse.error(413, "单份文件不能超过 20 MB，总请求不能超过 50 MB"));
    }

    /** 将带 HTTP 状态的业务异常转换为统一响应。 */
    @ExceptionHandler(ResponseStatusException.class)
    public ResponseEntity<ApiResponse<Void>> handleResponseStatusException(ResponseStatusException exception) {
        int statusCode = exception.getStatusCode().value();
        String message = exception.getReason() == null ? "request failed" : exception.getReason();
        return ResponseEntity.status(exception.getStatusCode())
                .body(ApiResponse.error(statusCode, message));
    }
}
