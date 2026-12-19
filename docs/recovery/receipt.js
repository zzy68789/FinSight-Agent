// 隔离库进程中断实测，仅保存核验所需的状态与事件摘要。
window.recoveryReceipt = {
  "schema": 1,
  "finishedAt": "2026-12-19T12:10:02.309Z",
  "mysql": "8.4.13",
  "cases": [
    {
      "mode": "evidence",
      "table": "stock_evidence_item",
      "ticker": "000333",
      "cuts": [
        5
      ],
      "status": "COMPLETED",
      "attempts": 2,
      "reports": 1,
      "evidence": 12,
      "turns": 6,
      "budget": 12,
      "calls": [
        {
          "name": "resolve_security",
          "status": "SUCCESS"
        },
        {
          "name": "get_annual_filing",
          "status": "INTERRUPTED"
        },
        {
          "name": "get_annual_filing",
          "status": "SUCCESS"
        },
        {
          "name": "calculate_financial_metrics",
          "status": "SUCCESS"
        },
        {
          "name": "assess_financial_risk",
          "status": "SUCCESS"
        },
        {
          "name": "check_evidence_coverage",
          "status": "SUCCESS"
        }
      ],
      "events": [
        {
          "seq": 1,
          "turn": 0,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": false,
          "cost": 0,
          "at": "2026-12-19T20:09:29"
        },
        {
          "seq": 2,
          "turn": 0,
          "type": "plan_created",
          "status": "DEGRADED",
          "at": "2026-12-19T20:09:29"
        },
        {
          "seq": 3,
          "turn": 1,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:29"
        },
        {
          "seq": 4,
          "turn": 1,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:29"
        },
        {
          "seq": 5,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:29"
        },
        {
          "seq": 6,
          "turn": 1,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": true,
          "cost": 2,
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 7,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 8,
          "turn": 2,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 9,
          "turn": 3,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "calculate_financial_metrics",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 10,
          "turn": 3,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "calculate_financial_metrics",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 11,
          "turn": 4,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "assess_financial_risk",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 12,
          "turn": 4,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "assess_financial_risk",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 13,
          "turn": 5,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "check_evidence_coverage",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 14,
          "turn": 5,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "check_evidence_coverage",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 15,
          "turn": 6,
          "type": "synthesis_started",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 16,
          "turn": 6,
          "type": "synthesis_completed",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 17,
          "turn": 6,
          "type": "review_completed",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:33"
        },
        {
          "seq": 18,
          "turn": 6,
          "type": "run_completed",
          "status": "SUCCESS",
          "cost": 6,
          "at": "2026-12-19T20:09:33"
        }
      ]
    },
    {
      "mode": "report",
      "table": "report",
      "ticker": "600519",
      "cuts": [
        15
      ],
      "status": "COMPLETED",
      "attempts": 2,
      "reports": 1,
      "evidence": 12,
      "turns": 6,
      "budget": 12,
      "calls": [
        {
          "name": "resolve_security",
          "status": "SUCCESS"
        },
        {
          "name": "get_annual_filing",
          "status": "SUCCESS"
        },
        {
          "name": "calculate_financial_metrics",
          "status": "SUCCESS"
        },
        {
          "name": "assess_financial_risk",
          "status": "SUCCESS"
        },
        {
          "name": "check_evidence_coverage",
          "status": "SUCCESS"
        }
      ],
      "events": [
        {
          "seq": 1,
          "turn": 0,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": false,
          "cost": 0,
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 2,
          "turn": 0,
          "type": "plan_created",
          "status": "DEGRADED",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 3,
          "turn": 1,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 4,
          "turn": 1,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 5,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 6,
          "turn": 2,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 7,
          "turn": 3,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "calculate_financial_metrics",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 8,
          "turn": 3,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "calculate_financial_metrics",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 9,
          "turn": 4,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "assess_financial_risk",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 10,
          "turn": 4,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "assess_financial_risk",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 11,
          "turn": 5,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "check_evidence_coverage",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 12,
          "turn": 5,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "check_evidence_coverage",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 13,
          "turn": 6,
          "type": "synthesis_started",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 14,
          "turn": 6,
          "type": "synthesis_completed",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 15,
          "turn": 6,
          "type": "review_completed",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:34"
        },
        {
          "seq": 16,
          "turn": 5,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": true,
          "cost": 5,
          "at": "2026-12-19T20:09:38"
        },
        {
          "seq": 17,
          "turn": 6,
          "type": "synthesis_started",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:38"
        },
        {
          "seq": 18,
          "turn": 6,
          "type": "synthesis_completed",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:38"
        },
        {
          "seq": 19,
          "turn": 6,
          "type": "review_completed",
          "status": "SUCCESS",
          "at": "2026-12-19T20:09:38"
        },
        {
          "seq": 20,
          "turn": 6,
          "type": "run_completed",
          "status": "SUCCESS",
          "cost": 5,
          "at": "2026-12-19T20:09:39"
        }
      ]
    },
    {
      "mode": "budget",
      "table": "stock_evidence_item",
      "ticker": "600519",
      "cuts": [
        5
      ],
      "status": "INSUFFICIENT_EVIDENCE",
      "attempts": 2,
      "reports": 0,
      "evidence": 0,
      "turns": 2,
      "budget": 2,
      "calls": [
        {
          "name": "resolve_security",
          "status": "SUCCESS"
        },
        {
          "name": "get_annual_filing",
          "status": "INTERRUPTED"
        }
      ],
      "events": [
        {
          "seq": 1,
          "turn": 0,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": false,
          "cost": 0,
          "at": "2026-12-19T20:09:39"
        },
        {
          "seq": 2,
          "turn": 0,
          "type": "plan_created",
          "status": "DEGRADED",
          "at": "2026-12-19T20:09:39"
        },
        {
          "seq": 3,
          "turn": 1,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:39"
        },
        {
          "seq": 4,
          "turn": 1,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:39"
        },
        {
          "seq": 5,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:39"
        },
        {
          "seq": 6,
          "turn": 1,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": true,
          "cost": 2,
          "at": "2026-12-19T20:09:44"
        },
        {
          "seq": 7,
          "turn": 2,
          "type": "run_stopped",
          "status": "DEGRADED",
          "cost": 2,
          "at": "2026-12-19T20:09:44"
        }
      ]
    },
    {
      "mode": "exhausted",
      "table": "stock_evidence_item",
      "ticker": "000333",
      "cuts": [
        5,
        7,
        9
      ],
      "status": "FAILED",
      "attempts": 3,
      "reports": 0,
      "evidence": 0,
      "turns": 2,
      "budget": 12,
      "calls": [
        {
          "name": "resolve_security",
          "status": "SUCCESS"
        },
        {
          "name": "get_annual_filing",
          "status": "INTERRUPTED"
        },
        {
          "name": "get_annual_filing",
          "status": "INTERRUPTED"
        },
        {
          "name": "get_annual_filing",
          "status": "INTERRUPTED"
        }
      ],
      "events": [
        {
          "seq": 1,
          "turn": 0,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": false,
          "cost": 0,
          "at": "2026-12-19T20:09:44"
        },
        {
          "seq": 2,
          "turn": 0,
          "type": "plan_created",
          "status": "DEGRADED",
          "at": "2026-12-19T20:09:44"
        },
        {
          "seq": 3,
          "turn": 1,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:44"
        },
        {
          "seq": 4,
          "turn": 1,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:44"
        },
        {
          "seq": 5,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:44"
        },
        {
          "seq": 6,
          "turn": 1,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": true,
          "cost": 2,
          "at": "2026-12-19T20:09:48"
        },
        {
          "seq": 7,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:48"
        },
        {
          "seq": 8,
          "turn": 1,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": true,
          "cost": 3,
          "at": "2026-12-19T20:09:52"
        },
        {
          "seq": 9,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:52"
        },
        {
          "seq": 10,
          "turn": 2,
          "type": "run_stopped",
          "status": "FAILED",
          "cost": 4,
          "at": "2026-12-19T20:09:56"
        }
      ]
    },
    {
      "mode": "handoff",
      "table": "stock_evidence_item",
      "ticker": "600519",
      "cuts": [
        5
      ],
      "deliveries": [
        13,
        13
      ],
      "status": "COMPLETED",
      "attempts": 2,
      "reports": 1,
      "evidence": 12,
      "turns": 6,
      "budget": 12,
      "calls": [
        {
          "name": "resolve_security",
          "status": "SUCCESS"
        },
        {
          "name": "get_annual_filing",
          "status": "INTERRUPTED"
        },
        {
          "name": "get_annual_filing",
          "status": "SUCCESS"
        },
        {
          "name": "calculate_financial_metrics",
          "status": "SUCCESS"
        },
        {
          "name": "assess_financial_risk",
          "status": "SUCCESS"
        },
        {
          "name": "check_evidence_coverage",
          "status": "SUCCESS"
        }
      ],
      "events": [
        {
          "seq": 1,
          "turn": 0,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": false,
          "cost": 0,
          "at": "2026-12-19T20:09:57"
        },
        {
          "seq": 2,
          "turn": 0,
          "type": "plan_created",
          "status": "DEGRADED",
          "at": "2026-12-19T20:09:57"
        },
        {
          "seq": 3,
          "turn": 1,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:57"
        },
        {
          "seq": 4,
          "turn": 1,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "resolve_security",
          "at": "2026-12-19T20:09:57"
        },
        {
          "seq": 5,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:09:57"
        },
        {
          "seq": 6,
          "turn": 1,
          "type": "run_created",
          "status": "SUCCESS",
          "resumed": true,
          "cost": 2,
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 7,
          "turn": 2,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 8,
          "turn": 2,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "get_annual_filing",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 9,
          "turn": 3,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "calculate_financial_metrics",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 10,
          "turn": 3,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "calculate_financial_metrics",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 11,
          "turn": 4,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "assess_financial_risk",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 12,
          "turn": 4,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "assess_financial_risk",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 13,
          "turn": 5,
          "type": "tool_started",
          "status": "RUNNING",
          "tool": "check_evidence_coverage",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 14,
          "turn": 5,
          "type": "tool_completed",
          "status": "SUCCESS",
          "tool": "check_evidence_coverage",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 15,
          "turn": 6,
          "type": "synthesis_started",
          "status": "SUCCESS",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 16,
          "turn": 6,
          "type": "review_completed",
          "status": "SUCCESS",
          "at": "2026-12-19T20:10:01"
        },
        {
          "seq": 17,
          "turn": 6,
          "type": "run_completed",
          "status": "SUCCESS",
          "cost": 6,
          "at": "2026-12-19T20:10:01"
        }
      ]
    }
  ]
}
