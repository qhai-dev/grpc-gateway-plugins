import axios, { type AxiosInstance, type AxiosRequestConfig } from "axios";
import type { HttpRequest, HttpRequestOptions } from "@examples/proto";

export interface AxiosTransportOptions {
  /** Base URL prepended to every generated path, e.g. "https://api.example.com". */
  baseURL?: string;
  /** Reuse a configured axios instance (interceptors, auth, timeouts, ...). */
  instance?: AxiosInstance;
  /** Extra axios request defaults merged into the created instance. */
  defaults?: AxiosRequestConfig;
}

/**
 * Wrap axios as the generated client's HttpRequest transport.
 *
 * The generated service only knows HttpRequest; axios handles the HTTP call,
 * JSON serialization, cancellation (AbortSignal) and non-2xx errors.
 */
export function createAxiosTransport(options: AxiosTransportOptions = {}): HttpRequest {
  const instance =
    options.instance ??
    axios.create({
      ...(options.baseURL !== undefined ? { baseURL: options.baseURL } : {}),
      ...options.defaults,
    });

  return async <T>(request: HttpRequestOptions): Promise<T> => {
    const headers =
      request.headers === undefined
        ? undefined
        : Object.fromEntries(new Headers(request.headers).entries());

    const response = await instance.request<T>({
      url: request.url,
      method: request.method,
      ...(headers !== undefined ? { headers } : {}),
      ...(request.body !== undefined ? { data: request.body } : {}),
      ...(request.signal !== undefined ? { signal: request.signal } : {}),
    });

    if (response.status === 204) return undefined as T;
    return response.data;
  };
}
