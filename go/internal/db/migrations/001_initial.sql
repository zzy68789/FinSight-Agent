CREATE TABLE IF NOT EXISTS fs_users (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '账号主键',
 username VARCHAR(48) NOT NULL UNIQUE COMMENT '登录名',
 email VARCHAR(254) NOT NULL DEFAULT '' COMMENT '可选邮箱',
 password_hash VARBINARY(100) NOT NULL COMMENT '密码散列',
 role VARCHAR(16) NOT NULL DEFAULT 'USER' COMMENT '用户或管理员',
 status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE' COMMENT '可用或停用',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间 UTC'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='Go 版独立账号';

CREATE TABLE IF NOT EXISTS fs_sessions (
 digest BINARY(32) NOT NULL PRIMARY KEY COMMENT '随机令牌的摘要',
 user_id BIGINT NOT NULL COMMENT '账号主键',
 expires_at DATETIME(6) NOT NULL COMMENT '过期时间 UTC',
 KEY session_expiry(expires_at),
 FOREIGN KEY (user_id) REFERENCES fs_users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='可撤销登录态';

CREATE TABLE IF NOT EXISTS fs_threads (
 owner_id BIGINT NOT NULL COMMENT '账号主键',
 thread_id VARCHAR(80) COLLATE utf8mb4_bin NOT NULL COMMENT '报告会话',
 version INT NOT NULL DEFAULT 0 COMMENT '最后提交的报告版本',
 PRIMARY KEY(owner_id,thread_id),
 FOREIGN KEY(owner_id) REFERENCES fs_users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='报告会话版本锁';

CREATE TABLE IF NOT EXISTS fs_tasks (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '研究任务主键',
 owner_id BIGINT NOT NULL COMMENT '所属用户',
 thread_id VARCHAR(80) COLLATE utf8mb4_bin NOT NULL COMMENT '报告会话',
 dedup VARCHAR(80) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL COMMENT '提交幂等键',
 request_hash BINARY(32) NOT NULL COMMENT '规范请求摘要',
 request_body JSON NOT NULL COMMENT '已校验的不可变请求',
 question VARCHAR(500) NOT NULL COMMENT '研究问题',
 ticker VARCHAR(10) NOT NULL COMMENT '证券代码',
 status VARCHAR(32) NOT NULL COMMENT '排队、执行或终态',
 checkpoint JSON NOT NULL COMMENT '可恢复的研究状态',
 checkpoint_hash BINARY(32) NOT NULL COMMENT '含原始请求和用户的检查点摘要',
 epoch BIGINT NOT NULL DEFAULT 0 COMMENT '单调租约代次',
 lease_until DATETIME(6) DEFAULT NULL COMMENT '租约到期时间 UTC',
 retry_count INT NOT NULL DEFAULT 0 COMMENT '接管次数',
 seq BIGINT NOT NULL DEFAULT 0 COMMENT '最新已提交事件序号',
 stop_reason VARCHAR(512) NOT NULL DEFAULT '' COMMENT '停止原因',
 deadline DATETIME(6) NOT NULL COMMENT '整体最迟完成时间 UTC',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间 UTC',
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6) COMMENT '更新时间 UTC',
 UNIQUE KEY submit_once(owner_id,dedup),
 KEY task_owner(owner_id,id),
 KEY task_count(owner_id,status),
 KEY task_consume(status,lease_until,id),
 FOREIGN KEY(owner_id,thread_id) REFERENCES fs_threads(owner_id,thread_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='持久化研究队列与检查点';

CREATE TABLE IF NOT EXISTS fs_turns (
 task_id BIGINT NOT NULL COMMENT '任务主键',
 turn_no INT NOT NULL COMMENT '轮次',
 tool VARCHAR(64) NOT NULL COMMENT '只读工具名',
 action JSON NOT NULL COMMENT '已决定的动作、参数与规划遥测',
 action_hash BINARY(32) NOT NULL COMMENT '完整动作摘要',
 status VARCHAR(16) NOT NULL COMMENT '已登记或已完成',
 observation JSON DEFAULT NULL COMMENT '工具观察结果',
 duration_ms INT NOT NULL DEFAULT 0 COMMENT '执行耗时毫秒',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '登记时间 UTC',
 PRIMARY KEY(task_id,turn_no),
 FOREIGN KEY(task_id) REFERENCES fs_tasks(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='逐轮动作与观察日志';

CREATE TABLE IF NOT EXISTS fs_events (
 task_id BIGINT NOT NULL COMMENT '任务主键',
 seq BIGINT NOT NULL COMMENT '任务内连续序号',
 step VARCHAR(48) NOT NULL COMMENT '事件类别',
 turn_no INT NOT NULL COMMENT '所属轮次',
 payload JSON NOT NULL COMMENT '已提交的事件内容',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '事件时间 UTC',
 PRIMARY KEY(task_id,seq),
 FOREIGN KEY(task_id) REFERENCES fs_tasks(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='SSE 与历史回放的统一事件流';

CREATE TABLE IF NOT EXISTS fs_reports (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '报告主键',
 task_id BIGINT NOT NULL UNIQUE COMMENT '原任务，每个任务最多一份报告',
 owner_id BIGINT NOT NULL COMMENT '所属用户',
 thread_id VARCHAR(80) COLLATE utf8mb4_bin NOT NULL COMMENT '会话',
 version INT NOT NULL COMMENT '同会话顺序版本',
 ticker VARCHAR(10) NOT NULL COMMENT '证券代码',
 title VARCHAR(200) NOT NULL COMMENT '报告标题',
 content MEDIUMTEXT NOT NULL COMMENT '核验通过的 Markdown 原文',
 snapshot JSON NOT NULL COMMENT '冻结原件、指标、证据与策略版本',
 digest BINARY(32) NOT NULL COMMENT '冻结状态规范化摘要',
 favorite BOOLEAN NOT NULL DEFAULT FALSE COMMENT '是否收藏',
 deleted_at DATETIME(6) DEFAULT NULL COMMENT '软删除时间 UTC',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '归档时间 UTC',
 UNIQUE KEY version_once(owner_id,thread_id,version),
 KEY report_owner(owner_id,deleted_at,id),
 FOREIGN KEY(task_id) REFERENCES fs_tasks(id),
 FOREIGN KEY(owner_id,thread_id) REFERENCES fs_threads(owner_id,thread_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='通过门禁的版本化报告';

CREATE TABLE IF NOT EXISTS fs_feedback (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '反馈主键',
 owner_id BIGINT NOT NULL COMMENT '用户主键',
 task_id BIGINT NOT NULL COMMENT '所复核的任务',
 category VARCHAR(40) NOT NULL COMMENT '反馈类别',
 detail VARCHAR(1000) NOT NULL COMMENT '问题描述',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '提交时间 UTC',
 FOREIGN KEY(task_id) REFERENCES fs_tasks(id),
 FOREIGN KEY(owner_id) REFERENCES fs_users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='问题反馈与回放关联';

CREATE TABLE IF NOT EXISTS fs_documents (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '文档主键',
 owner_id BIGINT NOT NULL COMMENT '所属用户',
 digest BINARY(32) NOT NULL COMMENT '原件或报告的摘要',
 name VARCHAR(200) NOT NULL COMMENT '标题或文件名',
 pages MEDIUMTEXT NOT NULL COMMENT '逐页文本的 JSON 数组',
 report_id BIGINT DEFAULT NULL COMMENT '来源报告，没有时为 PDF',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '导入时间 UTC',
 UNIQUE KEY owner_file(owner_id,digest),
 FOREIGN KEY(owner_id) REFERENCES fs_users(id),
 FOREIGN KEY(report_id) REFERENCES fs_reports(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户私有资料，不存原始 PDF';

CREATE TABLE IF NOT EXISTS fs_admin_audit (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '审计主键',
 actor_id BIGINT NOT NULL COMMENT '操作者',
 operation VARCHAR(64) NOT NULL COMMENT '操作名称',
 target_id BIGINT NOT NULL COMMENT '操作对象标识',
 detail VARCHAR(128) NOT NULL COMMENT '变更摘要',
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '操作时间 UTC'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='管理操作记录';
