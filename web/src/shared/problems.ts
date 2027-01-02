// SPDX-License-Identifier: AGPL-3.0-only

// Merges the findings of the probe into the entries and statuses that a visitor
// reads. The rules are in docs/outcomes.md.

import type {
  CheckResult,
  Endpoint,
  Finding,
  FindingKind,
  Severity,
} from "./result";

/** A finding, or two about the same address that one fix solves. */
export type ProblemKind = FindingKind | "older_expiring_soon";

export type ProblemPart = Omit<Finding, "kind"> & { kind: ProblemKind };

/** One entry of the list: a kind of problem, with every address that has it. */
export interface Problem {
  kind: ProblemKind;
  severity: Severity;
  ips: string[];
  /** One for each certificate, if the problem is about certificates. */
  parts: ProblemPart[];
}

export type AddressState =
  | { status: "valid" }
  | { status: "not_tested" }
  /** In the order of the entries. */
  | { status: "problems"; problems: Problem[] };

/** Returns the entries in the order of the probe's findings. */
export function problemsOf(result: CheckResult): Problem[] {
  const parts = [
    ...result.findings.flatMap((finding) =>
      splitByAddress(finding, result.findings),
    ),
    ...unexplained(result),
  ];
  const hasLikelyIncomplete = parts.some((p) => p.kind === "likely_incomplete");
  const problems = new Map<ProblemKind, Problem>();
  for (const part of parts) {
    // The two kinds of incomplete chain have the same fix, so they share one
    // entry. Each part keeps its own meaning.
    const kind =
      part.kind === "incomplete" && hasLikelyIncomplete
        ? "likely_incomplete"
        : part.kind;
    const problem = problems.get(kind);
    if (problem === undefined) {
      problems.set(kind, {
        kind,
        severity: part.severity,
        ips: part.ips,
        parts: [part],
      });
      continue;
    }
    problem.parts.push(part);
    problem.severity = worse(problem.severity, part.severity);
    problem.ips = result.endpoints
      .map((e) => e.ip)
      .filter((ip) => problem.ips.includes(ip) || part.ips.includes(ip));
  }
  return olderFirst([...problems.values()]);
}

/** The probe does not know the combined kind, so its place is settled here. */
function olderFirst(problems: Problem[]): Problem[] {
  const combined = problems.findIndex((p) => p.kind === "older_expiring_soon");
  const older = problems.find((p) => p.kind === "older_cert_served");
  if (combined < 0 || older === undefined) {
    return problems;
  }
  const others = problems.filter((p) => p !== older);
  const place = Math.min(combined, problems.indexOf(older));
  return others.toSpliced(place, 0, older);
}

export function needsAttention(problem: Problem): boolean {
  return problem.severity !== "information" && problem.ips.length > 0;
}

export function addressState(
  endpoint: Endpoint,
  problems: readonly Problem[],
): AddressState {
  const own = problems.filter(
    (p) => p.kind !== "leaf_differs" && p.ips.includes(endpoint.ip),
  );
  if (own.length > 0) {
    return { status: "problems", problems: own };
  }
  // problemsOf gives every other address a problem.
  return { status: endpoint.status === "not_tested" ? "not_tested" : "valid" };
}

/** Takes the addresses of an older certificate that also expires soon apart. */
function splitByAddress(
  finding: Finding,
  findings: readonly Finding[],
): ProblemPart[] {
  if (
    finding.kind !== "older_cert_served" &&
    finding.kind !== "cert_expiring_soon"
  ) {
    return [finding];
  }
  const other =
    finding.kind === "older_cert_served"
      ? "cert_expiring_soon"
      : "older_cert_served";
  const otherIps = findings
    .filter((f) => f.kind === other)
    .flatMap((f) => f.ips);
  const both = finding.ips.filter((ip) => otherIps.includes(ip));
  const alone = finding.ips.filter((ip) => !otherIps.includes(ip));
  const parts: ProblemPart[] = [];
  if (alone.length > 0) {
    parts.push({ ...finding, ips: alone });
  }
  // The finding about the older certificate names the newer one, so it is kept.
  if (both.length > 0 && finding.kind === "older_cert_served") {
    parts.push({ ...finding, kind: "older_expiring_soon", ips: both });
  }
  return parts;
}

/** Makes a problem of whatever is wrong in a result but has no finding. */
function unexplained(result: CheckResult): ProblemPart[] {
  const explained = result.findings
    .filter((f) => f.kind !== "leaf_differs")
    .flatMap((f) => f.ips);
  const ips = result.endpoints
    .filter(
      (e) =>
        !explained.includes(e.ip) &&
        e.status !== "not_tested" &&
        !(e.status === "ok" && e.valid),
    )
    .map((e) => e.ip);
  const unknownDns = result.dns.status === "unknown";
  const nothing = result.endpoints.length === 0 && result.findings.length === 0;
  if (ips.length === 0 && !unknownDns && !nothing) {
    return [];
  }
  return [
    {
      kind: "other",
      severity: "warning",
      ips,
      leaf_sha256: "",
      newer_leaf_sha256: "",
      expired_intermediate: null,
    },
  ];
}

function worse(a: Severity, b: Severity): Severity {
  const order: Severity[] = ["critical", "warning", "information"];
  return order.find((s) => s === a || s === b) ?? a;
}
