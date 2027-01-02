// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Reads the body of a request or response as text. Returns null, without
 * reading the rest, if it is longer than maxBytes, and if it is not UTF-8.
 */
export async function readText(
  body: ReadableStream<Uint8Array> | null,
  maxBytes: number,
): Promise<string | null> {
  const decoder = new TextDecoder("utf-8", { fatal: true });
  let text = "";
  let size = 0;
  for await (const chunk of body ?? []) {
    size += chunk.byteLength;
    if (size > maxBytes) {
      return null;
    }
    const part = decode(decoder, chunk);
    if (part === null) {
      return null;
    }
    text += part;
  }
  const end = decode(decoder);
  return end === null ? null : text + end;
}

function decode(decoder: TextDecoder, chunk?: Uint8Array): string | null {
  try {
    return decoder.decode(chunk, { stream: chunk !== undefined });
  } catch {
    return null;
  }
}

/** Returns undefined if the text is not JSON. */
export function parseJson(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
}
