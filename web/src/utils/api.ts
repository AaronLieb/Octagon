import API_URL, { getAuthHeaders } from '../config';

/**
 * Call the API and return the decoded response. Throws an Error with a message
 * that can be shown to the user, preferring the server's own explanation.
 */
export async function api<T = unknown>(path: string, init: RequestInit = {}): Promise<T> {
  let response: Response;
  try {
    response = await fetch(`${API_URL}${path}`, { headers: getAuthHeaders(), ...init });
  } catch {
    throw new Error("Can't reach the server");
  }

  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error || `Request failed (${response.status})`);
  }
  return response.json();
}

export const post = <T = unknown>(path: string, body: unknown) =>
  api<T>(path, { method: 'POST', body: JSON.stringify(body) });

export const errorMessage = (err: unknown) => (err instanceof Error ? err.message : 'An error occurred');
