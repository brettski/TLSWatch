// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "vitest";
import hostnames from "../../../testdata/hostnames.json";
import { normalizeHostname, readHostname } from "./hostname";

// The probe's tests read the same file, so that both accept the same hostnames.
test.each(Object.entries(hostnames.accepted))("accepts %j", (input, want) => {
  expect(normalizeHostname(input)).toBe(want);
});

test.each(hostnames.invalid)("refuses %j", (input) => {
  expect(normalizeHostname(input)).toBeNull();
});

test.each(hostnames.reserved)("leaves %j to the probe", (input) => {
  expect(normalizeHostname(input)).not.toBeNull();
});

test("limits a name to 253 characters", () => {
  const longest = "a.".repeat(125) + "com";
  expect(normalizeHostname(longest)).toBe(longest);
  expect(normalizeHostname(`a${longest}`)).toBeNull();
});

test.each([
  ["a hostname", " www.example.com ", "www.example.com"],
  ["a URL", "https://www.example.com/a?b=c#d", "www.example.com"],
  ["a scheme in upper case", "HTTPS://www.example.com/", "www.example.com"],
  ["a path without a scheme", "www.example.com/a b", "www.example.com"],
  ["a sign-in", "https://user:secret@example.com/", "example.com"],
  ["another scheme", "ldaps://b\u00fccher.example", "xn--bcher-kva.example"],
  ["no scheme, but slashes", "//www.example.com/", "www.example.com"],
  [
    "an international name",
    "B\u00dcCHER.example.com",
    "xn--bcher-kva.example.com",
  ],
  ["an unusual dot", "www\u3002example\u3002com", "www.example.com"],
])("reduces %s", (_, input, hostname) => {
  expect(readHostname(input)).toEqual({
    status: "ok",
    hostname,
    namesOtherPort: false,
  });
});

test.each([
  ["https://example.com:8443/", true],
  ["example.com:8443", true],
  ["http://example.com:80/", true],
  ["example.com:443", false],
  ["http://example.com/", false],
])("sees whether %s names another port", (input, namesOtherPort) => {
  expect(readHostname(input)).toEqual({
    status: "ok",
    hostname: "example.com",
    namesOtherPort,
  });
});

test.each([
  "",
  "https://",
  "router",
  "192.0.2.1",
  "https://3221225985/", // 192.0.2.1 as one number
  "[2001:db8::1]",
  "2001:db8::1",
  "two words.com",
])("refuses the input %j", (input) => {
  expect(readHostname(input)).toEqual({ status: "invalid" });
});
