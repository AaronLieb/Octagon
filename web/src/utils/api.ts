import API_URL, { getAuthHeaders } from '../config';
import { ErrorCode, ErrorResponse } from '../types';

/** An error the server answered, with its code when a client may act on its kind. */
export class ApiError extends Error {
  constructor(message: string, readonly status: number, readonly code?: ErrorCode) {
    super(message);
  }
}

/**
 * Call the API and return the decoded response. Throws an Error with a message
 * that can be shown to the user, preferring the server's own explanation: an
 * ApiError if the server answered.
 */
export async function api<T = unknown>(path: string, init: RequestInit = {}): Promise<T> {
  let response: Response;
  try {
    response = await fetch(`${API_URL}${path}`, { headers: getAuthHeaders(), ...init });
  } catch {
    throw new Error("Can't reach the server");
  }

  if (!response.ok) {
    const body: Partial<ErrorResponse> | null = await response.json().catch(() => null);
    throw new ApiError(body?.error || `Request failed (${response.status})`, response.status, body?.code);
  }
  return response.json();
}

export const post = <T = unknown>(path: string, body: unknown) =>
  api<T>(path, { method: 'POST', body: JSON.stringify(body) });

export const errorMessage = (err: unknown) => (err instanceof Error ? err.message : 'An error occurred');

export const errorCode = (err: unknown) => (err instanceof ApiError ? err.code : undefined);
