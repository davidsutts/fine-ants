export const enum method {
  GET = "GET",
  POST = "POST",
  PUT = "PUT",
  DELETE = "DELETE",
}

export function apiRequest<T>(
  url: string,
  method: method,
  data?: any,
): Promise<T> {
  const headers: Record<string, string> = {};
  if (data !== undefined && typeof data === "string") {
    headers["Content-Type"] = "application/json";
  }
  return fetch(url, {
    method: method,
    headers,
    body: data,
  })
    .then(async (resp) => {
      if (!resp.ok) {
        const body = await resp.text();
        throw new Error(`API ${resp.status}: ${body || resp.statusText}`);
      }
      return resp.json();
    })
    .catch((err) => {
      console.error("API Error:", err);
      throw err;
    });
}
