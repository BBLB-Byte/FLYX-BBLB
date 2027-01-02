import test from "node:test";
import assert from "node:assert/strict";

import {
  buildForwardImportResult,
  evaluateForwardMutation,
} from "./import-result.ts";

test("evaluateForwardMutation preserves the exact pending warning", () => {
  const warning = "服务器 entry-a 命令已发出但响应超时，实际状态待确认";
  const evaluation = evaluateForwardMutation({
    code: 0,
    data: { warnings: [warning] },
  });

  assert.equal(evaluation.outcome, "warning");
  assert.deepEqual(evaluation.warnings, [warning]);
});

test("buildForwardImportResult keeps pending warnings on the import row", () => {
  const warning = "服务器 entry-a 连接超时，命令未下发";
  const result = buildForwardImportResult(
    1,
    "1.1.1.1:443|rule",
    "rule",
    { code: 0, data: { warnings: [warning] } },
    "创建成功",
  );

  assert.equal(result.outcome, "warning");
  assert.equal(result.success, true);
  assert.deepEqual(result.warnings, [warning]);
  assert.match(result.message, /已保存，有警告/);
});
