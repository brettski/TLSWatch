// SPDX-License-Identifier: AGPL-3.0-only

// The codes of docs/spec.md, under "Web API".
const statuses = {
  not_found: 404,
  method_not_allowed: 405,
  invalid_request: 400,
  invalid_hostname: 400,
  reserved_hostname: 400,
  bot_check_failed: 403,
  control_unavailable: 503,
  probe_failed: 503,
  internal_error: 500,
};

export type ErrorCode = keyof typeof statuses;

export function errorResponse(
  code: ErrorCode,
  requestId: string,
  headers: Record<string, string> = {},
): Response {
  return jsonResponse(
    statuses[code],
    { error: code, request_id: requestId },
    headers,
  );
}

export function jsonResponse(
  status: number,
  body: unknown,
  headers: Record<string, string> = {},
): Response {
  return Response.json(body, {
    status,
    headers: {
      "Cache-Control": "no-store",
      "X-Content-Type-Options": "nosniff",
      ...headers,
    },
  });
}
