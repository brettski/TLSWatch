// SPDX-License-Identifier: AGPL-3.0-only

// The part of the probe's result that the page and the Worker use, and the
// checks that turn unknown JSON into it. The format is in docs/spec.md.

export type Severity = "critical" | "warning" | "information";

/** A row of docs/outcomes.md. "other" is a finding that has no row there. */
export type FindingKind =
  | "cert_expired"
  | "cert_expired_replaced"
  | "cert_not_yet_valid"
  | "name_mismatch"
  | "self_signed"
  | "incomplete"
  | "likely_incomplete"
  | "expired_intermediate"
  | "untrusted"
  | "older_cert_served"
  | "cert_expiring_soon"
  | "no_answer"
  | "refused"
  | "not_tls"
  | "certificate_unreadable"
  | "failed_after_certificate"
  | "tls_unknown"
  | "handshake_failed"
  | "endpoint_blocked"
  | "dns_name_not_found"
  | "dns_no_addresses"
  | "dns_lookup_failed"
  | "dns_partial"
  | "leaf_differs"
  | "other";

export interface Name {
  common_name: string;
  organization: string;
}

export interface Finding {
  kind: FindingKind;
  severity: Severity;
  ips: string[];
  leaf_sha256: string;
  newer_leaf_sha256: string;
  expired_intermediate: { subject: Name; not_after: Date } | null;
}

export interface Endpoint {
  ip: string;
  status:
    | "ok"
    | "connect_failed"
    | "timeout"
    | "tls_failed"
    | "blocked"
    | "not_tested"
    | "unknown";
  reason: string;
  leaf_sha256: string;
  tls_version: string;
  cipher: string;
  /** Trusted, in date and for this hostname. */
  valid: boolean;
}

export interface Certificate {
  subject: Name;
  issuer: Name;
  names: string[];
  names_omitted: number;
  not_before: Date;
  not_after: Date;
}

export interface CheckResult {
  hostname: string;
  region: string;
  started_at: Date;
  dns: {
    status:
      | "ok"
      | "partial"
      | "name_not_found"
      | "no_addresses"
      | "lookup_failed"
      | "unknown";
    failed_lookups: string[];
    addresses_skipped: number;
  };
  endpoints: Endpoint[];
  certificates: Map<string, Certificate>;
  findings: Finding[];
}

/**
 * Checks a result of the probe. Returns null if it is not one, or if its major
 * version is unknown. Unknown fields are ignored, and an unknown value becomes
 * "unknown" or "other". A missing text becomes "".
 */
export function parseResult(data: unknown): CheckResult | null {
  try {
    return readResult(data);
  } catch (error) {
    if (error instanceof FormatError) {
      return null;
    }
    throw error;
  }
}

class FormatError extends Error {}

function readResult(data: unknown): CheckResult {
  const result = object(data);
  if (!text(result.schema_version).startsWith("1.")) {
    throw new FormatError("schema_version");
  }
  const dns = object(result.dns);
  return {
    hostname: text(object(result.target).hostname),
    region: text(object(result.vantage).region),
    started_at: date(result.started_at),
    dns: {
      status: known(
        dns.status,
        [
          "ok",
          "partial",
          "name_not_found",
          "no_addresses",
          "lookup_failed",
        ] as const,
        "unknown",
      ),
      failed_lookups: list(dns.failed_lookups).map(text),
      addresses_skipped: count(dns.addresses_skipped),
    },
    endpoints: list(result.endpoints).map(readEndpoint),
    certificates: new Map(
      Object.entries(object(result.certificates)).map(
        ([sha256, certificate]) => [sha256, readCertificate(certificate)],
      ),
    ),
    findings: list(result.findings).map(readFinding),
  };
}

function readEndpoint(data: unknown): Endpoint {
  const endpoint = object(data);
  const validation = object(endpoint.validation ?? {});
  return {
    ip: text(endpoint.ip),
    status: known(
      endpoint.status,
      [
        "ok",
        "connect_failed",
        "timeout",
        "tls_failed",
        "blocked",
        "not_tested",
      ] as const,
      "unknown",
    ),
    reason: optionalText(endpoint.reason),
    leaf_sha256: optionalText(endpoint.leaf_sha256),
    tls_version: optionalText(endpoint.tls_version),
    cipher: optionalText(endpoint.cipher),
    valid:
      validation.trusted === true &&
      validation.name_match === true &&
      validation.in_date === true,
  };
}

function readCertificate(data: unknown): Certificate {
  const certificate = object(data);
  return {
    subject: readName(certificate.subject),
    issuer: readName(certificate.issuer),
    // The probe sends null for a certificate without names.
    names: list(certificate.names ?? []).map(text),
    names_omitted: count(certificate.names_omitted ?? 0),
    not_before: date(certificate.not_before),
    not_after: date(certificate.not_after),
  };
}

function readName(data: unknown): Name {
  const name = object(data);
  return {
    common_name: optionalText(name.common_name),
    organization: optionalText(name.organization),
  };
}

function readFinding(data: unknown): Finding {
  const finding = object(data);
  const newer = optionalText(finding.newer_leaf_sha256);
  const kind = findingKind(text(finding.code), optionalText(finding.cause));
  const severity = known(
    finding.severity,
    ["critical", "warning", "information"] as const,
    "warning",
  );
  const expired = finding.expired_intermediate;
  return {
    kind:
      kind === "cert_expired" && newer !== "" ? "cert_expired_replaced" : kind,
    // An unknown problem is never just information.
    severity:
      kind === "other" && severity === "information" ? "warning" : severity,
    ips: list(finding.ips).map(text),
    leaf_sha256: optionalText(finding.leaf_sha256),
    newer_leaf_sha256: newer,
    expired_intermediate:
      expired === undefined
        ? null
        : {
            subject: readName(object(expired).subject),
            not_after: date(object(expired).not_after),
          },
  };
}

function findingKind(code: string, cause: string): FindingKind {
  switch (code) {
    case "cert_expired":
    case "cert_not_yet_valid":
    case "name_mismatch":
    case "older_cert_served":
    case "cert_expiring_soon":
    case "endpoint_blocked":
    case "dns_name_not_found":
    case "dns_no_addresses":
    case "dns_lookup_failed":
    case "dns_partial":
    case "leaf_differs":
      return code;
    case "chain_untrusted":
      switch (cause) {
        case "self_signed":
        case "incomplete":
        case "likely_incomplete":
        case "expired_intermediate":
          return cause;
        case "other":
          return "untrusted";
        default:
          return "other";
      }
    case "endpoint_failed":
    case "all_endpoints_failed":
      switch (cause) {
        case "no_answer":
        case "refused":
        case "not_tls":
        case "certificate_unreadable":
        case "failed_after_certificate":
        case "handshake_failed":
          return cause;
        case "unknown":
          return "tls_unknown";
        default:
          return "other";
      }
    default:
      return "other";
  }
}

function object(data: unknown): Record<string, unknown> {
  if (typeof data !== "object" || data === null || Array.isArray(data)) {
    throw new FormatError("expected an object");
  }
  return Object.fromEntries(Object.entries(data));
}

function list(data: unknown): unknown[] {
  if (!Array.isArray(data)) {
    throw new FormatError("expected a list");
  }
  return data;
}

function text(data: unknown): string {
  if (typeof data !== "string") {
    throw new FormatError("expected a text");
  }
  return data;
}

function optionalText(data: unknown): string {
  return data === undefined ? "" : text(data);
}

function count(data: unknown): number {
  if (typeof data !== "number" || !Number.isInteger(data) || data < 0) {
    throw new FormatError("expected a count");
  }
  return data;
}

function date(data: unknown): Date {
  const value = new Date(text(data));
  if (Number.isNaN(value.getTime())) {
    throw new FormatError("expected a date");
  }
  return value;
}

function known<T extends string, U extends string>(
  data: unknown,
  values: readonly T[],
  otherwise: U,
): T | U {
  const value = text(data);
  return values.find((v) => v === value) ?? otherwise;
}
