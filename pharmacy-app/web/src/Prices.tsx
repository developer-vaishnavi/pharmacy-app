import { FormEvent, useEffect, useState } from "react";

type Price = { id: string; manufacturer: string; brand_name: string; generic_name: string; ptr: string; ptc: string };
const fields: [keyof Price, string][] = [["manufacturer", "Manufacturer"], ["brand_name", "Brand name"], ["generic_name", "Generic name"], ["ptr", "PTR (₹)"], ["ptc", "PTC (₹)"]];

export function Prices() {
  const [list, setList] = useState<Price[]>([]);
  const [editing, setEditing] = useState<Price>();
  const [search, setSearch] = useState("");
  const [error, setError] = useState("");

  async function call(path = "", init?: RequestInit) {
    setError("");
    try {
      const res = await fetch("/api/v1/prices" + path, init);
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
    const body = JSON.stringify(Object.fromEntries(new FormData(form)));
    if (await call("", { method: "POST", body, headers: { "Content-Type": "application/json" } })) {
      setEditing(undefined);
      form.reset();
    }
  }

  function upload(file?: File) {
    if (!file) return;
    const body = new FormData();
    body.append("file", file);
    call("/import", { method: "PUT", body });
  }

  const shown = list.filter((p) => `${p.brand_name} ${p.generic_name} ${p.manufacturer}`.toLowerCase().includes(search.toLowerCase()));

  return <section>
    <h2>Price list</h2>
    {error && <p role="alert">{error}</p>}
    <label>Upload .xlsx or .csv with headings Manufacturer, Brand, Generic, PTR, PTC
      <input type="file" accept=".csv,.xlsx" onChange={(e) => { upload(e.target.files?.[0]); e.target.value = ""; }} />
    </label>
    <form key={editing?.id ?? "new"} onSubmit={add}>
      {fields.map(([name, label]) => <label key={name}>{label}
        <input name={name} defaultValue={editing?.[name]} readOnly={!!editing && (name === "manufacturer" || name === "brand_name")} required />
      </label>)}
      <button>{editing ? "Save changes" : "Add price"}</button>{" "}
      {editing && <button type="button" className="plain" onClick={() => setEditing(undefined)}>Cancel</button>}
    </form>
    <label>Search prices<input type="search" value={search} onChange={(e) => setSearch(e.target.value)} /></label>
    <p>{list.length} entries{shown.length > 100 && ", showing the first 100 matches"}.</p>
    {shown.slice(0, 100).map((p) => <article key={p.id}>
      <p><strong>{p.brand_name}</strong> ({p.generic_name})<br />{p.manufacturer}<br />PTR ₹{p.ptr}, PTC ₹{p.ptc}</p>
      <button className="plain" onClick={() => setEditing(p)}>Edit</button>{" "}
      <button className="plain" onClick={() => confirm(`Delete ${p.brand_name}?`) && call("/" + p.id, { method: "DELETE" })}>Delete</button>
    </article>)}
  </section>;
}
