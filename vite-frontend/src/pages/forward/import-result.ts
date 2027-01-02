export type ForwardSaveOutcome = "success" | "warning" | "failed";

export interface ForwardMutationEnvelope {
  code: number;
  msg?: string;
  data?: unknown;
}

export interface ForwardSaveEvaluation {
  outcome: ForwardSaveOutcome;
  warnings: string[];
  message: string;
}

export interface ForwardImportResult {
  lineNumber: number;
  line: string;
  outcome: ForwardSaveOutcome;
  success: boolean;
  message: string;
  warnings: string[];
  forwardName?: string;
}

export function extractForwardWarnings(data: unknown): string[] {
  if (!data || typeof data !== "object") return [];

  const raw = (data as { warnings?: unknown }).warnings;

  if (!Array.isArray(raw)) return [];

  const warnings: string[] = [];
  const seen = new Set<string>();

  for (const item of raw) {
    if (typeof item !== "string") continue;

    const warning = item.trim();

    if (!warning || seen.has(warning)) continue;

    seen.add(warning);
    warnings.push(warning);
  }

  return warnings;
}

export function evaluateForwardMutation(
  response: ForwardMutationEnvelope,
): ForwardSaveEvaluation {
  if (response.code !== 0) {
    return {
      outcome: "failed",
      warnings: [],
      message: response.msg?.trim() || "操作失败",
    };
  }

  const warnings = extractForwardWarnings(response.data);

  if (warnings.length > 0) {
    return {
      outcome: "warning",
      warnings,
      message: "已保存，有警告",
    };
  }

  return {
    outcome: "success",
    warnings: [],
    message: "保存成功",
  };
}

export function buildForwardImportResult(
  lineNumber: number,
  line: string,
  forwardName: string | undefined,
  response: ForwardMutationEnvelope,
  successMessage: string,
): ForwardImportResult {
  const evaluation = evaluateForwardMutation(response);

  let message = evaluation.message;

  if (evaluation.outcome === "success") {
    message = successMessage;
  } else if (evaluation.outcome === "warning") {
    message = `${successMessage}（已保存，有警告）`;
  }

  return {
    lineNumber,
    line,
    outcome: evaluation.outcome,
    success: evaluation.outcome !== "failed",
    message,
    warnings: evaluation.warnings,
    forwardName,
  };
}

export function failedForwardImportResult(
  lineNumber: number,
  line: string,
  message: string,
  forwardName?: string,
): ForwardImportResult {
  return {
    lineNumber,
    line,
    outcome: "failed",
    success: false,
    message,
    warnings: [],
    forwardName,
  };
}
