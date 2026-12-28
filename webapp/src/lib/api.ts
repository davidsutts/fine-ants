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
  return fetch(url, {
    method: method,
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
