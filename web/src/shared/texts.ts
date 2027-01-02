// SPDX-License-Identifier: AGPL-3.0-only

// The texts of docs/outcomes.md for each kind of problem.

import {
  daysBetween,
  formatDate,
  formatDays,
  formatName,
  joinWords,
} from "./format";
import type { Problem, ProblemKind, ProblemPart } from "./problems";
import type { CheckResult } from "./result";

export interface ProblemText {
  title: string;
  /** One for each certificate that differs. */
  meanings: string[];
  /** Empty if there is nothing to fix. */
  fix: string;
}

const warning = "Browsers show visitors a security warning.";

export function problemText(
  problem: Problem,
  result: CheckResult,
): ProblemText {
  const meanings = problem.parts.map((part) => meaning(part, result));
  return {
    title: titles[problem.kind],
    meanings: [...new Set(meanings)].filter((text) => text !== ""),
    fix: fix(problem, result.hostname),
  };
}

const titles: Record<ProblemKind, string> = {
  cert_expired: "Expired",
  cert_expired_replaced: "Expired",
  cert_not_yet_valid: "Not valid yet",
  name_mismatch: "Wrong name",
  self_signed: "Self-signed certificate",
  incomplete: "Incomplete chain",
  likely_incomplete: "Likely incomplete chain",
  expired_intermediate: "Expired intermediate",
  untrusted: "Not trusted",
  older_cert_served: "Older certificate",
  older_expiring_soon: "Older certificate, expires soon",
  cert_expiring_soon: "Expires soon",
  no_answer: "No answer",
  refused: "Refused",
  not_tls: "No TLS on port 443",
  certificate_unreadable: "Unreadable certificate",
  failed_after_certificate: "TLS failed after the certificate",
  tls_unknown: "TLS failed, cause unknown",
  handshake_failed: "TLS failed",
  endpoint_blocked: "Not public",
  dns_name_not_found: "Name not found",
  dns_no_addresses: "No address",
  dns_lookup_failed: "DNS lookup failed",
  dns_partial: "DNS lookup partly failed",
  leaf_differs: "Different certificates",
  other: "Other problem",
};

/** What the address table shows. One address can have several. */
export function statusLabels(kind: ProblemKind): string[] {
  if (kind === "older_expiring_soon") {
    return ["Older certificate", "Expires soon"];
  }
  if (isTlsFailure(kind)) {
    return ["TLS failed"];
  }
  return isUntrusted(kind) ? ["Not trusted"] : [titles[kind]];
}

/** Whether the address gave no secure connection. */
export function isFailure(kind: ProblemKind): boolean {
  return kind === "no_answer" || kind === "refused" || isTlsFailure(kind);
}

function isTlsFailure(kind: ProblemKind): boolean {
  return (
    kind === "not_tls" ||
    kind === "certificate_unreadable" ||
    kind === "failed_after_certificate" ||
    kind === "tls_unknown" ||
    kind === "handshake_failed"
  );
}

function isUntrusted(kind: ProblemKind): boolean {
  return (
    kind === "self_signed" ||
    kind === "incomplete" ||
    kind === "likely_incomplete" ||
    kind === "expired_intermediate" ||
    kind === "untrusted"
  );
}

function meaning(part: ProblemPart, result: CheckResult): string {
  // Missing if the probe left the certificate out to limit the result's size.
  const leaf = result.certificates.get(part.leaf_sha256);
  const newer = result.certificates.get(part.newer_leaf_sha256);
  const now = result.started_at;
  switch (part.kind) {
    case "cert_expired":
    case "cert_expired_replaced": {
      const since =
        leaf &&
        `It expired ${formatDays(daysBetween(leaf.not_after, now))} ago, on ${formatDate(leaf.not_after)}.`;
      const replaced =
        part.kind === "cert_expired_replaced" &&
        "Another address serves a new, valid certificate.";
      return sentences(since, warning, replaced);
    }
    case "cert_not_yet_valid":
      return leaf
        ? `It starts on ${formatDate(leaf.not_before)}. Until then, browsers show visitors a security warning.`
        : warning;
    case "name_mismatch":
      return sentences(
        leaf && coveredNames(leaf.names, leaf.names_omitted, result.hostname),
        warning,
      );
    case "self_signed":
      return `No certificate authority vouches for it. ${warning}`;
    case "incomplete":
      return `${missingCertificate(part, result, "The host does not send")} Some browsers, and many apps and scripts, refuse to connect.`;
    case "likely_incomplete":
      return `${missingCertificate(part, result, "The missing certificate is likely")} If that is a private authority, only devices set up to trust it will connect.`;
    case "expired_intermediate": {
      if (part.expired_intermediate === null) {
        return "An intermediate certificate has expired.";
      }
      const name = formatName(part.expired_intermediate.subject);
      const subject =
        name === ""
          ? "An intermediate certificate"
          : `The intermediate certificate "${name}"`;
      return `${subject} expired on ${formatDate(part.expired_intermediate.not_after)}.`;
    }
    case "untrusted":
      return "We could not link it to a public authority that is trusted for websites. If it is from a private authority, only devices set up to trust it will connect.";
    case "older_cert_served":
    case "older_expiring_soon":
      return sentences(
        leaf &&
          newer &&
          `It was issued on ${formatDate(leaf.not_before)}, the new one on ${formatDate(newer.not_before)}.`,
        part.kind === "older_expiring_soon" &&
          leaf &&
          `It expires on ${formatDate(leaf.not_after)}.`,
      );
    case "cert_expiring_soon":
      return leaf
        ? `It is still valid for ${formatDays(daysBetween(now, leaf.not_after))}, until ${formatDate(leaf.not_after)}.`
        : "";
    case "no_answer":
      return "No connection on port 443. Visitors sent there may see the site fail.";
    case "refused":
      return "The host refuses connections on port 443.";
    case "not_tls":
      return "Port 443 answers, but not with TLS.";
    case "certificate_unreadable":
      return "The host sends a certificate that we could not read, or more than 100 KiB of certificates, which is our limit.";
    case "failed_after_certificate":
      return "The host sends its certificate, but the secure connection then fails.";
    case "tls_unknown":
      return "We could not complete the TLS handshake. The cause can be the host, or a limit of our checker, such as a very large key.";
    case "handshake_failed":
      return "The host accepts the connection on port 443, but does not complete the TLS handshake.";
    case "endpoint_blocked":
      return "It is a private or reserved address, so visitors on the internet cannot reach it.";
    case "dns_name_not_found":
      return "DNS has no record of it, so there is no host to connect to.";
    case "dns_no_addresses":
      return "The name exists in DNS, but has no A or AAAA record.";
    case "dns_lookup_failed":
      return "The fault may be temporary, or not the site's.";
    case "dns_partial":
      return failedLookup(result);
    case "leaf_differs":
      return "Some sites do this on purpose, such as an RSA and ECDSA pair, to support older devices.";
    case "other":
      return "Our checker found something that this page has no text for.";
    default:
      return part.kind satisfies never;
  }
}

function fix(problem: Problem, hostname: string): string {
  const several = problem.ips.length > 1;
  const host = several ? "these hosts" : "this host";
  switch (problem.kind) {
    case "cert_expired":
      return "Install a current certificate.";
    case "cert_expired_replaced":
    case "older_expiring_soon":
      return `Install the new certificate on ${host}.`;
    case "cert_not_yet_valid":
      return "Install a certificate that is already valid.";
    case "name_mismatch":
      return `Install a certificate that includes ${hostname}.`;
    case "self_signed":
      return "Install a certificate from a certificate authority.";
    case "incomplete":
    case "likely_incomplete":
      return "Install the full chain file from your certificate provider (often named fullchain.pem).";
    case "expired_intermediate":
      return "Install the current full chain file.";
    case "untrusted":
      return "Install a server certificate from a public certificate authority, with its full chain file.";
    case "older_cert_served":
      return `Install the new certificate on ${host}, unless each host has its own on purpose.`;
    case "cert_expiring_soon":
      return "Renew the certificate.";
    case "no_answer":
      return several
        ? "Check the hosts and their firewalls, or remove their addresses from DNS."
        : "Check the host and its firewall, or remove its address from DNS.";
    case "refused":
      return "Check that something is listening on port 443.";
    case "not_tls":
      return "Turn on TLS for port 443.";
    case "certificate_unreadable":
      return "Replace the certificate or chain file.";
    case "failed_after_certificate":
      return "Check that the private key matches the certificate.";
    case "tls_unknown":
      return several
        ? "Check the TLS settings of these hosts and the size of their keys."
        : "Check the host's TLS settings and the size of its key.";
    case "handshake_failed":
      return several
        ? "Check the TLS settings of these hosts."
        : "Check the host's TLS settings.";
    case "endpoint_blocked":
      return `Remove the ${several ? "addresses" : "address"} from public DNS, unless the name is for internal use.`;
    case "dns_name_not_found":
      return "Check the spelling. If the name is new, wait a few minutes.";
    case "dns_no_addresses":
      return "Add an A or AAAA record.";
    case "dns_lookup_failed":
    case "dns_partial":
      return "Check again. If it repeats, check the domain's name servers.";
    case "leaf_differs":
      return "";
    case "other":
      return "See the raw result.";
    default:
      return problem.kind satisfies never;
  }
}

/** Says which lookup failed when the other one found addresses. */
export function failedLookup(result: CheckResult): string {
  const family = result.dns.failed_lookups.includes("AAAA") ? "IPv6" : "IPv4";
  return `The ${family} lookup failed, so some addresses may be missing.`;
}

function coveredNames(
  names: readonly string[],
  omitted: number,
  hostname: string,
): string {
  if (names.length === 0) {
    return "It lists no hostname.";
  }
  const shown = names.slice(0, 3); // the probe puts the closest names first
  const more = names.length - shown.length + omitted;
  const all = more > 0 ? [...shown, `${more} more`] : shown;
  return `It covers ${joinWords(all)}, not ${hostname}.`;
}

function missingCertificate(
  part: ProblemPart,
  result: CheckResult,
  before: string,
): string {
  const issuer = result.certificates.get(part.leaf_sha256)?.issuer;
  const name = issuer === undefined ? "" : formatName(issuer);
  return name === ""
    ? "The host does not send the certificate that issued this one."
    : `${before} "${name}".`;
}

function sentences(...parts: (string | false | undefined)[]): string {
  return parts.filter(Boolean).join(" ");
}
