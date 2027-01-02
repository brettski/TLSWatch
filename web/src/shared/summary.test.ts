// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "vitest";
import cases from "../../../testdata/results.json";
import { addressState, problemsOf } from "./problems";
import { type CheckResult, parseResult } from "./result";
import { summarize } from "./summary";
import { problemText, statusLabels } from "./texts";

function parsed(data: unknown): CheckResult {
  const result = parseResult(data);
  if (result === null) {
    throw new Error("parseResult refused the result");
  }
  return result;
}

// One case for each row of docs/outcomes.md. The probe's tests check that it
// reports these findings for these addresses and certificates.
test.each(cases)("words $name", ({ result: data, page }) => {
  const result = parsed(data);
  const problems = problemsOf(result);
  const { band, headline, facts } = summarize(result, problems);
  expect({
    band,
    headline,
    facts,
    problems: problems.map((problem) => ({
      severity: problem.severity,
      ips: problem.ips,
      ...problemText(problem, result),
    })),
    statuses: result.endpoints.map((endpoint) => {
      const state = addressState(endpoint, problems);
      switch (state.status) {
        case "valid":
          return ["Valid"];
        case "not_tested":
          return ["Not tested"];
        case "problems":
          return state.problems.flatMap((p) => statusLabels(p.kind));
        default:
          return state satisfies never;
      }
    }),
  }).toEqual(page);
});

const [valid] = cases;

test.each([
  ["example.com", "other names, such as www.example.com, separately."],
  ["www.example.com", "other names, such as example.com, separately."],
  [
    "www.shop.example.com",
    "other names, such as shop.example.com, separately.",
  ],
  ["shop.example.com", "other names separately."],
  ["www.com", "other names separately."],
])("says that only %s was checked", (hostname, end) => {
  const result = { ...parsed(valid?.result), hostname };
  expect(summarize(result, []).onlyThisName).toBe(
    `We checked ${hostname} only. Redirects are not followed, so check ${end}`,
  );
});

test("leaves out the details of a certificate that the result omits", () => {
  const expired = cases.find((c) => c.name === "cert_expired");
  const result = { ...parsed(expired?.result), certificates: new Map() };
  expect(
    problemsOf(result).map((p) => problemText(p, result).meanings),
  ).toEqual([["Browsers show visitors a security warning."]]);
});

test("does not guess the days if an older certificate is left out", () => {
  const older = cases.find(
    (c) => c.name === "several older certificates that expire soon",
  );
  const result = parsed(older?.result);
  result.certificates.delete("sooner");
  const problems = problemsOf(result);
  expect(summarize(result, problems).headline).toBe(
    "2 of 3 addresses serve an older certificate that expires soon.",
  );
  result.certificates.clear();
  expect(problems.map((p) => problemText(p, result).meanings)).toEqual([[]]);
});

test("does not say what was checked if no address was ok", () => {
  const untested = cases.find((c) => c.name === "every address not tested");
  expect(summarize(parsed(untested?.result), []).onlyThisName).toBe("");
});

test("ignores unknown fields of a newer minor version", () => {
  expect(
    parseResult({ ...valid?.result, schema_version: "1.7", added: {} }),
  ).toEqual(parsed(valid?.result));
});

test.each([
  ["another major version", { schema_version: "2.0" }],
  ["a major version that starts with 1", { schema_version: "10.0" }],
  ["no findings", { findings: undefined }],
  ["a finding without addresses", { findings: [{ code: "cert_expired" }] }],
  ["an invalid date", { started_at: "soon" }],
  ["endpoints that are not a list", { endpoints: {} }],
])("refuses a result with %s", (_, change) => {
  expect(parseResult({ ...valid?.result, ...change })).toBeNull();
});

test.each([null, "text", [], { error: "internal_error" }])(
  "refuses %j, which is no result",
  (data) => {
    expect(parseResult(data)).toBeNull();
  },
);
