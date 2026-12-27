import { ChangeEvent, FormEvent, useEffect, useState } from "react";

type Pharmacist = { id: string; name: string; registration_number: string; consent: boolean; has_photo: boolean };

async function call(path: string, method = "GET", body?: BodyInit, type = "application/json") {
  const res = await fetch("/api/v1/pharmacists" + path, { method, body, headers: body ? { "Content-Type": type } : {} });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error ?? "Could not reach the server. Try again.");
  return data;
}

export function Pharmacists() {
  const [list, setList] = useState<Pharmacist[]>([]);
  const [error, setError] = useState("");
  const [version, setVersion] = useState(0); // reloads photos
  const [adding, setAdding] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = async () => { setList(await call("")); setLoaded(true); setVersion((v) => v + 1); };
  const run = async (work: () => Promise<unknown>) => {
    setError("");
    try { await work(); await load(); } catch (e) { setError((e as Error).message); }
  };
  useEffect(() => { run(async () => {}); }, []);

  async function add(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const file = data.get("photo") as File;
    if (file.size > 2 * 1024 * 1024) return setError("Photo must be 2 MB or smaller.");
    setBusy(true);
    setError("");
    try {
      const { id } = await call("", "POST", JSON.stringify({ name: data.get("name"), registration_number: data.get("registration_number") }));
      setAdding(false); // saved: close the form even if a later step fails
      try {
        if (file.size) await call(`/${id}/photo`, "PUT", file, file.type);
        if (data.get("consent")) await call(`/${id}/consent`, "POST", JSON.stringify({ given: true }));
      } finally {
        await load();
      }
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  function upload(id: string, e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (file) run(() => call(`/${id}/photo`, "PUT", file, file.type));
    e.target.value = "";
  }

  return <section>
    <h2>Pharmacists</h2>
    {error && <p role="alert">{error}</p>}
    {list.map((p) => <article key={p.id}>
      <p><strong>{p.name}</strong><br />Registration number {p.registration_number}</p>
      {p.has_photo && <img src={`/api/v1/pharmacists/${p.id}/photo?v=${version}`} alt={`Photo of ${p.name}`} width="96" />}
      <label>{p.has_photo ? "Change photo" : "Add photo"} (JPG or PNG, up to 2 MB)<input type="file" accept="image/jpeg,image/png" onChange={(e) => upload(p.id, e)} /></label>
      <label className="check">
        <input type="checkbox" checked={p.consent} onChange={(e) => run(() => call(`/${p.id}/consent`, "POST", JSON.stringify({ given: e.target.checked })))} />
        The pharmacist agrees to show their name, registration number and photo on the public page.
      </label>
      {!p.consent && <p>Not shown publicly without consent, so your disclosure is incomplete.</p>}
      <button className="plain" onClick={() => confirm(`Delete ${p.name}?`) && run(() => call(`/${p.id}`, "DELETE"))}>Delete</button>
    </article>)}
    {loaded && (adding || list.length === 0 ? (
      <form onSubmit={add}>
        <h3>New pharmacist</h3>
        <label>Pharmacist name<input name="name" required /></label>
        <label>Registration number<input name="registration_number" required /></label>
        <label>Photo (JPG or PNG, up to 2 MB)<input name="photo" type="file" accept="image/jpeg,image/png" /></label>
        <label className="check"><input name="consent" type="checkbox" />The pharmacist agrees to show their name, registration number and photo on the public page.</label>
        <button disabled={busy}>Save pharmacist</button>{" "}
        {list.length > 0 && <button type="button" className="plain" onClick={() => setAdding(false)}>Cancel</button>}
      </form>
    ) : (
      <button className="plain" onClick={() => setAdding(true)}>Add another pharmacist</button>
    ))}
  </section>;
}
