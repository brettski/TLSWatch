// SPDX-License-Identifier: AGPL-3.0-only

// The headline, the color of the band and the lines below the headline, by the
// rules of docs/outcomes.md.

import { daysBetween, formatDate, formatDays } from "./format";
import { addressState, needsAttention, type Problem } from "./problems";
import type { CheckResult, Endpoint } from "./result";
import { failedLookup, isFailure, statusLabels } from "./texts";

export type Band = "red" | "amber" | "green" | "neutral";

export interface Summary {
  band: Band;
  headline: string;
  facts: string[];
  /** Empty if no address could be checked. */
  onlyThisName: string;
}

export function summarize(
  result: CheckResult,
  problems: readonly Problem[],
): Summary {
  const someOk = result.endpoints.some((e) => e.status === "ok");
  const { band, headline } = someOk
    ? { band: bandOf(problems), headline: headlineOf(result, problems) }
    : result.endpoints.length > 0
      ? noneOk(result, problems)
      : noAddress(result, problems);
  return {
    band,
    headline,
    facts: factsOf(result, problems),
    onlyThisName: someOk ? onlyThisName(result.hostname) : "",
  };
}

function bandOf(problems: readonly Problem[]): Band {
  if (problems.some((p) => p.severity === "critical")) {
    return "red";
  }
  return problems.some((p) => p.severity === "warning") ? "amber" : "green";
}

// The headline if at least one address is ok.

function headlineOf(result: CheckResult, problems: readonly Problem[]): string {
  const concerned = attentionIps(problems);
  const kinds = problems.filter(needsAttention);
  const [only] = kinds;
  if (only !== undefined) {
    const count = countAddresses(result, problems, concerned.length);
    return kinds.length > 1
      ? `${count.text} ${count.one ? "needs" : "need"} attention.`
      : `${count.text} ${predicate(only, result, count.one)}`;
  }
  if (problems.some((p) => p.kind === "other")) {
    return "Our checker found a problem that this page cannot explain yet.";
  }
  const ok = result.endpoints.filter((e) => e.status === "ok");
  if (problems.some((p) => p.kind === "leaf_differs")) {
    const leaves = new Set(ok.map((e) => e.leaf_sha256)).size;
    return `The ${ok.length} addresses serve ${leaves} different valid certificates.`;
  }
  const count = countAddresses(result, problems, ok.length);
  return count.one
    ? `${count.text} serves a valid certificate.`
    : `${count.text} serve the same valid certificate.`;
}

function attentionIps(problems: readonly Problem[]): string[] {
  return [...new Set(problems.filter(needsAttention).flatMap((p) => p.ips))];
}

/** Writes how many addresses are concerned, as the subject of a sentence. */
function countAddresses(
  result: CheckResult,
  problems: readonly Problem[],
  concerned: number,
): { text: string; one: boolean } {
  const total = result.endpoints.filter(
    (e) => addressState(e, problems).status !== "not_tested",
  ).length;
  const one = concerned === 1;
  if (concerned < total) {
    return { text: `${concerned} of ${total} addresses`, one };
  }
  const allChecked =
    total === result.endpoints.length &&
    result.dns.addresses_skipped === 0 &&
    result.dns.failed_lookups.length === 0;
  if (one) {
    return {
      text: allChecked ? "The only address" : "The only address we checked",
      one,
    };
  }
  if (!allChecked) {
    return { text: "All addresses we checked", one };
  }
  return {
    text: total === 2 ? "Both addresses" : `All ${total} addresses`,
    one,
  };
}

/** The rest of the headline for a single kind of problem. */
function predicate(
  problem: Problem,
  result: CheckResult,
  one: boolean,
): string {
  const serve = one ? "serves" : "serve";
  const does = one ? "does" : "do";
  switch (problem.kind) {
    case "cert_expired":
    case "cert_expired_replaced":
      return `${serve} an expired certificate.`;
    case "cert_not_yet_valid":
      return `${serve} a certificate that is not valid yet.`;
    case "name_mismatch":
      return `${serve} a certificate for a different name.`;
    case "self_signed":
      return `${serve} a self-signed certificate.`;
    case "incomplete":
      return `${serve} an incomplete chain.`;
    case "likely_incomplete":
    case "untrusted":
      return `${serve} a certificate that is not trusted.`;
    case "expired_intermediate":
      return `${serve} a chain with an expired certificate.`;
    case "older_cert_served":
      return `${serve} an older certificate.`;
    case "older_expiring_soon": {
      const leaves = problem.parts.flatMap(
        (part) => result.certificates.get(part.leaf_sha256) ?? [],
      );
      const days = leaves.map((leaf) =>
        daysBetween(result.started_at, leaf.not_after),
      );
      // One that the result leaves out could be the earliest.
      return leaves.length === problem.parts.length
        ? `${serve} an older certificate that expires in ${formatDays(Math.min(...days))}.`
        : `${serve} an older certificate that expires soon.`;
    }
    case "cert_expiring_soon":
      return `${serve} a certificate that expires soon.`;
    case "no_answer":
      return `${does} not answer.`;
    case "refused":
      return `${one ? "refuses" : "refuse"} the connection.`;
    case "not_tls":
    case "certificate_unreadable":
    case "failed_after_certificate":
    case "tls_unknown":
    case "handshake_failed":
      return `${does} not complete a secure connection.`;
    case "endpoint_blocked":
      return `${one ? "is" : "are"} not public.`;
    case "leaf_differs":
      return "serve different valid certificates.";
    case "other":
    // These belong to no address, so they never get here.
    case "dns_name_not_found":
    case "dns_no_addresses":
    case "dns_lookup_failed":
    case "dns_partial":
      return `${one ? "has" : "have"} a problem that this page cannot explain yet.`;
    default:
      return problem.kind satisfies never;
  }
}

// The headline if addresses were found and none is ok.

function noneOk(
  result: CheckResult,
  problems: readonly Problem[],
): { band: Band; headline: string } {
  const notChecked = `${result.hostname} could not be checked`;
  const states = result.endpoints.map((e) => addressState(e, problems));
  if (states.every((s) => s.status === "not_tested")) {
    return {
      band: "neutral",
      headline: `${notChecked}. The fault is ours, not the site's.`,
    };
  }
  const failures = new Set(
    problems
      .filter((p) => isFailure(p.kind))
      .flatMap((p) => statusLabels(p.kind)),
  );
  if (failures.size > 0) {
    const others = problems.some(
      (p) => p.kind === "other" && needsAttention(p),
    );
    return {
      band: "red",
      headline: `${notChecked}, because ${failureReason(failures, others)}.`,
    };
  }
  const blocked = result.endpoints.filter((e) => e.status === "blocked").length;
  const untested = states.filter((s) => s.status === "not_tested").length;
  const unknown = problems.some((p) => p.kind === "other");
  if (!unknown && blocked === states.length) {
    return {
      band: "amber",
      headline: `${notChecked}, because it has no public address.`,
    };
  }
  if (!unknown && blocked + untested === states.length) {
    return {
      band: "amber",
      headline: `${notChecked}. Some addresses are not public, and we could not test the others.`,
    };
  }
  return cannotExplain(notChecked, problems);
}

function failureReason(failures: ReadonlySet<string>, others: boolean): string {
  if (failures.size === 1 && !others) {
    if (failures.has("No answer")) {
      return "no address answered";
    }
    if (failures.has("Refused")) {
      return "every connection was refused";
    }
    return "no secure connection could be completed";
  }
  return "every connection failed";
}

// The headline if no address was found.

function noAddress(
  result: CheckResult,
  problems: readonly Problem[],
): { band: Band; headline: string } {
  const notChecked = `${result.hostname} could not be checked`;
  const reason = [
    { kind: "dns_name_not_found", text: "the name does not exist" },
    { kind: "dns_no_addresses", text: "the name has no address" },
    { kind: "dns_lookup_failed", text: "DNS did not answer" },
  ].find(({ kind }) => kind === problems[0]?.kind);
  return reason === undefined
    ? cannotExplain(notChecked, problems)
    : {
        band: bandOf(problems),
        headline: `${notChecked}, because ${reason.text}.`,
      };
}

function cannotExplain(
  notChecked: string,
  problems: readonly Problem[],
): { band: Band; headline: string } {
  return {
    band: bandOf(problems) === "red" ? "red" : "amber",
    headline: `${notChecked}, because of a problem that this page cannot explain yet.`,
  };
}

// The lines below the headline.

function factsOf(result: CheckResult, problems: readonly Problem[]): string[] {
  const attention = attentionIps(problems);
  const untested = result.endpoints.filter(
    (e) => addressState(e, problems).status === "not_tested",
  );
  const rest = result.endpoints.filter(
    (e) => !attention.includes(e.ip) && !untested.includes(e),
  );
  const leaf = commonLeaf(rest);
  const facts: string[] = [];
  if (attention.length > 0) {
    if (leaf !== "") {
      facts.push(
        rest.length === 1
          ? "The other address serves a valid certificate."
          : `The other ${rest.length} serve the same valid certificate.`,
      );
    }
  } else if (rest.length > 0) {
    const certificate = result.certificates.get(leaf);
    if (certificate !== undefined) {
      facts.push(`It is valid until ${formatDate(certificate.not_after)}.`);
    } else if (problems.some((p) => p.kind === "leaf_differs")) {
      facts.push("None of them expires soon.");
    }
    if (problems.every((p) => p.severity === "information")) {
      facts.push("Nothing to fix.");
    }
  }
  if (untested.length > 0 && untested.length < result.endpoints.length) {
    facts.push(
      `${untested.length} more ${untested.length === 1 ? "was" : "were"} not tested, because ${untestedReason(untested)}. The fault is ours, not the site's.`,
    );
  }
  const skipped = result.dns.addresses_skipped;
  if (skipped > 0) {
    // The probe sets the limit, and then checks exactly that many.
    facts.push(
      `${skipped} ${skipped === 1 ? "was" : "were"} skipped, because we check at most ${result.endpoints.length}.`,
    );
  }
  if (result.dns.status === "partial") {
    facts.push(failedLookup(result));
  }
  return facts;
}

/** The leaf that every address serves, or "" if they are not all ok with it. */
function commonLeaf(endpoints: readonly Endpoint[]): string {
  const first = endpoints[0]?.leaf_sha256 ?? "";
  return endpoints.every((e) => e.status === "ok" && e.leaf_sha256 === first)
    ? first
    : "";
}

function untestedReason(untested: readonly Endpoint[]): string {
  const [reason, ...others] = new Set(untested.map((e) => e.reason));
  switch (others.length === 0 ? (reason ?? "") : "") {
    case "ipv6_unavailable":
      return "our IPv6 connection is down";
    case "time_limit":
      return "the check ran out of time";
    case "probe_error":
      return "our checker had an error";
    default:
      return "of a problem on our side";
  }
}

function onlyThisName(hostname: string): string {
  const labels = hostname.split(".");
  const isWww = labels[0] === "www";
  let example = "";
  if (labels.length === 2 && !isWww) {
    example = `, such as www.${hostname},`;
  } else if (labels.length > 2 && isWww) {
    example = `, such as ${labels.slice(1).join(".")},`;
  }
  return `We checked ${hostname} only. Redirects are not followed, so check other names${example} separately.`;
}
