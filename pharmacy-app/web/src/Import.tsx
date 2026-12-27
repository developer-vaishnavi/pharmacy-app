import { useState } from "react";

type Result = {
  headers: string[]; columns: number[]; valid: number; saved: boolean; error_count: number; errors: string[] | null;
  preview: { medicine_name: string; manufacturer: string; quantity: number | null; available: boolean }[] | null;
};
const fields = [["name", "Medicine name"], ["manufacturer", "Manufacturer"], ["quantity", "Quantity"], ["available", "Availability"]];

export function Import({ done }: { done: () => void }) {
  const [file, setFile] = useState<File>();
  const [result, setResult] = useState<Result>();
  const [replace, setReplace] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function send(f: File, columns?: number[], commit = false) {
    setBusy(true);
    setError("");
    const body = new FormData();
    body.append("file", f);
    columns?.forEach((c, i) => body.append(fields[i][0], String(c)));
    body.append("replace", String(replace));
    body.append("commit", String(commit));
    try {
      const res = await fetch("/api/v1/stock/import", { method: "PUT", body });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error ?? "Could not reach the server. Try again.");
      setResult(data);
      if (data.saved) done();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return <article>
    <h3>Upload Excel or CSV</h3>
    <label>Stock file (.xlsx or .csv, up to 5 MB)
      <input type="file" accept=".csv,.xlsx" disabled={busy} onChange={(e) => {
        const f = e.target.files?.[0];
        setFile(f); setResult(undefined); setReplace(false);
        if (f) send(f);
      }} />
    </label>
    {error && <p role="alert">{error}</p>}
    {file && result && (result.saved ? <p role="status">Saved {result.valid} medicines.</p> : <>
      {fields.map(([key, label], i) => <label key={key}>{label} column
        <select value={result.columns[i]} disabled={busy} onChange={(e) => send(file, result.columns.map((c, j) => j === i ? Number(e.target.value) : c))}>
          <option value={-1}>Not in file</option>
          {result.headers.map((h, n) => <option key={n} value={n}>{h || `Column ${n + 1}`}</option>)}
        </select>
      </label>)}
      {result.columns[0] < 0 ? <p>Choose the medicine name column.</p> : <>
        <p>{result.valid} rows ready, {result.error_count} with errors. First rows:</p>
        <table><thead><tr><th>Medicine</th><th>Quantity</th><th>Company</th></tr></thead>
          <tbody>{result.preview?.map((p, i) => <tr key={i}><td>{p.medicine_name}</td><td>{p.quantity}</td><td>{p.manufacturer}</td></tr>)}</tbody></table>
        {result.errors && <ul role="alert">{result.errors.map((m) => <li key={m}>{m}</li>)}</ul>}
        <label className="check"><input type="checkbox" checked={replace} onChange={(e) => setReplace(e.target.checked)} />Replace my whole stock list with this file</label>
        <button disabled={busy || result.valid === 0 || (replace && result.error_count > 0)}
          onClick={() => (!replace || confirm("Delete current stock and replace it with this file?")) && send(file, result.columns, true)}>
          Save {result.valid} medicines
        </button>
      </>}
    </>)}
  </article>;
}
