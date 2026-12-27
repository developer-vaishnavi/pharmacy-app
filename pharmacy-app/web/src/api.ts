export async function api<T = { message: string }>(path: string, body?: object): Promise<T> {
  const res = await fetch("/api/v1" + path, body && {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error ?? "Could not reach the server. Try again.");
  return data as T;
}
