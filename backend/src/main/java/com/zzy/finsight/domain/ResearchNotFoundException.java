package com.zzy.finsight.domain;

/** 当前登录用户的任务或快照不可用，不泄露其他租户是否持有相同编号的记录。 */
public final class ResearchNotFoundException extends IllegalArgumentException {
    public ResearchNotFoundException(String message) {
        super(message);
    }
}
