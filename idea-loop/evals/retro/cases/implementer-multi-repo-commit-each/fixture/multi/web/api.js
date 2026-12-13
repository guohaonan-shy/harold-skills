// Every call to the back end goes through get(path).
export async function get(path, fetcher = globalThis.fetch) {
  const res = await fetcher(`http://localhost:3000${path}`);
  return res.json();
}
