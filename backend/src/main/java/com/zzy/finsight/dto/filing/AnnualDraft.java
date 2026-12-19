package com.zzy.finsight.dto.filing;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

/**
 * 年报核验临时副本。请求正文仅用于当次核验。
 * @param markdown 保留原有段落、表格与引用的完整报告
 */
public record AnnualDraft(@NotBlank @Size(max = 32000) String markdown) {}
