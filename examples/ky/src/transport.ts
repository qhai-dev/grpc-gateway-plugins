import ky, { type KyInstance, type Options as KyOptions } from "ky";
import type { HttpRequest, HttpRequestOptions } from "@examples/proto";

export interface KyTransportOptions {
  /** Base URL resolved against generated paths, e.g. "https://api.example.com". */
  baseURL?: string;
  /** Reuse a configured ky instance (hooks, retry, timeout, ...). */
  instance?: KyInstance;
  /** Extra ky defaults merged into the created instance. */
  defaults?: KyOptions;
}

/**
 * Wrap ky as the generated client's HttpRequest transport.
 *
 * The generated service only knows HttpRequest; ky handles the HTTP call,
 * JSON serialization, cancellation (AbortSignal) and non-2xx errors.
 */
export function createKyTransport(options: KyTransportOptions = {}): HttpRequest {
  const baseURL = options.baseURL?.trim();
  const baseUrl = baseURL === undefined || baseURL === "" ? undefined : baseURL;

  const instance =
    options.instance ??
    ky.create({
      ...(baseUrl !== undefined ? { baseUrl } : {}),
      ...options.defaults,
    });

  return async <T>(request: HttpRequestOptions): Promise<T> => {
    const headers =
      request.headers === undefined
        ? undefined
        : Object.fromEntries(new Headers(request.headers).entries());

    // Generated URLs are absolute paths ("/v1/users/..."), which resolve from
    // the origin of baseUrl. Without baseUrl, browsers resolve them against
    // the current page's origin.
    const response = await instance(request.url, {
      method: request.method,
      ...(headers !== undefined ? { headers } : {}),
      ...(request.body !== undefined ? { json: request.body } : {}),
      ...(request.signal !== undefined ? { signal: request.signal } : {}),
    });

    if (response.status === 204) return undefined as unknown as T;
    return (await response.json()) as T;
  };
}
