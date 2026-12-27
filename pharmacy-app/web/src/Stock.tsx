import { FormEvent, useEffect, useState } from "react";
import { Import } from "./Import";

type Item = { id: string; medicine_name: string; manufacturer: string; quantity: number | null; available: boolean };
type List = { show_quantities: boolean; updated_at: string | null; total: number; items: Item[] };

async function call(path: string, method = "GET", body?: object) {
  const res = await fetch("/api/v1/stock" + path, {
    method, body: body && JSON.stringify(body), headers: body ? { "Content-Type": "application/json" } : {},
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error ?? "Could not reach the server. Try again.");
  return data;
}

export function Stock() {
  const [list, setList] = useState<List>();
  const [search, setSearch] = useState("");
  const [editing, setEditing] = useState<Item | null>(null);
  const [error, setError] = useState("");
  const [changes, setChanges] = useState(0);

  useEffect(() => {
    let stale = false; // ignore replies to an older search
    call("?q=" + encodeURIComponent(search))
      .then((data) => { if (!stale) setList(data); })
      .catch((e) => { if (!stale) setError(e.message); });
    return () => { stale = true; };
  }, [search, changes]);

  async function run(work: () => Promise<unknown>) {
    setError("");
    try { await work(); setChanges((n) => n + 1); return true; }
    catch (e) { setError((e as Error).message); return false; }
  }

  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const data = new FormData(form);
    const quantity = data.get("quantity");
    const item = {
      medicine_name: data.get("medicine_name"),
      manufacturer: data.get("manufacturer"),
      quantity: quantity === "" || quantity == null ? null : Number(quantity),
      available: data.get("available") === "yes",
    };
    if (await run(() => call(editing ? "/" + editing.id : "", editing ? "PUT" : "POST", item))) {
      setEditing(null);
      form.reset();
    }
  }

  return <section id="stock">
    <h2>Stock</h2>
    <p>{list?.updated_at ? "Last updated " + new Date(list.updated_at).toLocaleString("en-IN") : "No stock added yet."}</p>
    <form key={editing?.id ?? "new"} onSubmit={save}>
      <h3>{editing ? "Edit medicine" : "Add medicine"}</h3>
      <label>Medicine name<input name="medicine_name" defaultValue={editing?.medicine_name} maxLength={200} required /></label>
      <label>Manufacturer (optional)<input name="manufacturer" defaultValue={editing?.manufacturer} maxLength={200} /></label>
      <label>Quantity<input name="quantity" type="number" min="0" max="1000000" defaultValue={editing?.quantity ?? ""} /></label>
      <label>Availability
        <select name="available" defaultValue={editing?.available === false ? "no" : "yes"}>
          <option value="yes">In stock</option><option value="no">Out of stock</option>
        </select>
      </label>
      {error && <p role="alert">{error}</p>}
      <button>{editing ? "Save changes" : "Add medicine"}</button>{" "}
      {editing && <button type="button" className="plain" onClick={() => { setEditing(null); setError(""); }}>Cancel</button>}
    </form>
    <Import done={() => setChanges((n) => n + 1)} />
    <label>Search your stock<input type="search" value={search} onChange={(e) => setSearch(e.target.value)} /></label>
    {list && list.total > list.items.length && <p>Showing {list.items.length} of {list.total}. Search to narrow the list.</p>}
    {list && search && list.total === 0 && <p>No medicine matches this search.</p>}
    {list?.items.map((i) => <article key={i.id}>
      <p><strong>{i.medicine_name}</strong><br />Quantity: {i.quantity ?? "not entered"}<br />Company: {i.manufacturer || "not entered"}<br />{i.available ? "In stock" : "Out of stock"}</p>
      <button className="plain" onClick={() => { setEditing(i); setError(""); document.getElementById("stock")?.scrollIntoView(); }}>Edit</button>{" "}
      <button className="plain" onClick={() => confirm(`Delete ${i.medicine_name}?`) && run(() => call("/" + i.id, "DELETE"))}>Delete</button>
    </article>)}
  </section>;
}
