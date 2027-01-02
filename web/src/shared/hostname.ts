// SPDX-License-Identifier: AGPL-3.0-only

export type HostnameInput =
  | { status: "ok"; hostname: string; namesOtherPort: boolean }
  | { status: "invalid" };

/**
 * Reads what a visitor typed: a hostname, or a URL that is reduced to one.
 * Reserved names are "ok", because only the probe holds the list of them.
 */
export function readHostname(input: string): HostnameInput {
  // Every scheme becomes https, because URL converts international names only
  // for the schemes that it knows.
  const address = input.trim().replace(/^([a-z][a-z0-9+.-]*:)?\/\//i, "");
  let url: URL;
  try {
    url = new URL(`https://${address}`);
  } catch {
    return { status: "invalid" };
  }
  const hostname = normalizeHostname(url.hostname);
  if (hostname === null) {
    return { status: "invalid" };
  }
  // URL leaves out 443, the default port of https.
  return { status: "ok", hostname, namesOtherPort: url.port !== "" };
}

/**
 * Returns an ASCII hostname in lower case without a trailing dot, or null if it
 * is not a full hostname. The probe applies the same rules, and both are tested
 * with testdata/hostnames.json.
 */
export function normalizeHostname(hostname: string): string | null {
  const name = hostname.endsWith(".") ? hostname.slice(0, -1) : hostname;
  const labels = name.split(".");
  const last = labels.at(-1) ?? "";
  if (
    name.length > 253 ||
    labels.length < 2 ||
    !labels.every(isLabel) ||
    // Every spelling of an IPv4 address ends this way, and no real name does.
    /^[0-9]/.test(last)
  ) {
    return null;
  }
  return name.toLowerCase();
}

// Some served hostnames contain underscores.
function isLabel(label: string): boolean {
  return (
    label.length <= 63 && /^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?$/i.test(label)
  );
}
