import { FormEvent, ReactNode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { api } from "./api";
import { Pharmacists } from "./Pharmacists";
import { Stock } from "./Stock";
import { Licences } from "./Licences";
import { Prices } from "./Prices";
import "./style.css";

type Me = { slug: string; name: string; status: string; type: string };
type Mode = "email" | "otp" | "signup";
type Field = [name: string, label: string, type?: string];

// Shown by the browser next to the field that is wrong.
const rules: Record<string, { pattern?: string; minLength?: number; title: string }> = {
  slug: { pattern: "[a-z0-9][a-z0-9\\-]{1,61}[a-z0-9]", title: "3 to 63 small letters, numbers or hyphens, for example test-pharmacy-1" },
  phone: { pattern: "[6-9][0-9]{9}", title: "10 digits starting with 6 to 9, without +91 or spaces" },
  password: { minLength: 10, title: "At least 10 characters" },
  code: { pattern: "[0-9]{6}", title: "The 6 digits of the code" },
};

const signupFields: Field[] = [
  ["name", "Pharmacy name"],
  ["slug", "Web address name (small letters, numbers, hyphens)"],
  ["address", "Licensed premises address"],
  ["holder_name", "Licence holder name"],
  ["holder_address", "Licence holder address"],
  ["email", "Email", "email"],
  ["phone", "Mobile number (10 digits)", "tel"],
  ["password", "Password (10 or more characters)", "password"],
];

function Inputs({ fields, check = true }: { fields: Field[]; check?: boolean }) {
  return <>{fields.map(([name, label, type = "text"]) => (
    <label key={name}>{label}<input name={name} type={type} required {...(check ? rules[name] : {})} /></label>
  ))}</>;
}

function Auth({ done }: { done: () => Promise<void> }) {
  const [mode, setMode] = useState<Mode>("email");
  const [sent, setSent] = useState(false);
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  function change(m: Mode) { setMode(m); setSent(false); setNote(""); setError(""); }

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>;
    setBusy(true);
    setError("");
    try {
      if (mode === "otp" && !sent) {
        setNote((await api("/auth/otp/request", { phone: data.phone })).message);
        setSent(true);
      } else {
        const path = mode === "signup" ? "signup" : mode === "otp" ? "otp/verify" : "login";
        await api("/auth/" + path, data);
        await done();
      }
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  let fields: ReactNode;
  let action: string;
  if (mode === "signup") {
    action = "Create account";
    fields = <>
      <label>Pharmacy type
        <select name="type"><option value="retail">Retail medical store</option><option value="hospital">Hospital pharmacy</option></select>
      </label>
      <Inputs fields={signupFields} />
    </>;
  } else if (mode === "otp") {
    action = sent ? "Log in" : "Send code";
    fields = <>
      <Inputs fields={[["phone", "Mobile number", "tel"]]} />
      {sent && <Inputs fields={[["code", "6-digit code"]]} />}
    </>;
  } else {
    action = "Log in";
    fields = <Inputs check={false} fields={[["email", "Email", "email"], ["password", "Password", "password"]]} />;
  }

  const tabs: [Mode, string][] = [["email", "Email login"], ["otp", "Mobile OTP"], ["signup", "Sign up"]];
  return (
    <main>
      <nav aria-label="Choose how to continue">
        {tabs.map(([m, label]) => (
          <button key={m} type="button" className={m === mode ? "" : "plain"} aria-pressed={m === mode} onClick={() => change(m)}>{label}</button>
        ))}
      </nav>
      <h1>{mode === "signup" ? "Register your pharmacy" : "Log in to your pharmacy"}</h1>
      <form key={mode} onSubmit={submit}>
        {fields}
        {note && <p role="status">{note}</p>}
        {error && <p role="alert">{error}</p>}
        <button disabled={busy}>{action}</button>
      </form>
    </main>
  );
}

function App() {
  const [me, setMe] = useState<Me | null | undefined>(undefined);
  const [error, setError] = useState("");
  const load = async () => { setMe(await api<Me>("/me")); };
  useEffect(() => { load().catch(() => setMe(null)); }, []);

  async function logout() {
    try { await api("/auth/logout", {}); setMe(null); setError(""); }
    catch (err) { setError((err as Error).message); }
  }

  return <>
    <header>Pharmacy page manager{me && <button onClick={logout}>Log out</button>}</header>
    {me === undefined ? <main>Loading</main> : me === null ? <Auth done={load} /> : (
      <main>
        <h1>{me.name}</h1>
        <dl>
          <dt>Public page address</dt><dd>{me.slug}.{location.host}</dd>
          <dt>Status</dt><dd>{me.status === "draft" ? "Draft, not visible to customers yet" : me.status}</dd>
        </dl>
        {error && <p role="alert">{error}</p>}
        <Licences />
        <Pharmacists />
        <Stock />
        {me.type === "hospital" && <Prices />}
      </main>
    )}
  </>;
}

createRoot(document.getElementById("root")!).render(<App />);
