import { FormEvent, useEffect, useState } from "react";

type Licence = { id: string; form_type: string; licence_number: string };

export function Licences() {
  const [list, setList] = useState<Licence[]>([]);
  const [error, setError] = useState("");

  async function call(path = "", method = "GET", body?: object) {
    setError("");
    try {
      const res = await fetch("/api/v1/licences" + path, {
        method, body: body && JSON.stringify(body), headers: body ? { "Content-Type": "application/json" } : {},
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error ?? "Could not reach the server. Try again.");
      setList(data);
      return true;
    } catch (e) {
      setError((e as Error).message);
      return false;
    }
  }
  useEffect(() => { call(); }, []);

  async function add(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    if (await call("", "POST", Object.fromEntries(new FormData(form)))) form.reset();
  }

  return <section>
    <h2>Drug licences</h2>
    {error && <p role="alert">{error}</p>}
    {list.map((l) => <article key={l.id}>
      <p><strong>{l.form_type}</strong>: {l.licence_number}</p>
      <button className="plain" onClick={() => confirm("Delete this licence?") && call("/" + l.id, "DELETE")}>Delete</button>
    </article>)}
    <form onSubmit={add}>
      <label>Form type<input name="form_type" placeholder="Form 20" required /></label>
      <label>Licence number<input name="licence_number" required /></label>
      <button>Add licence</button>
    </form>
  </section>;
}
