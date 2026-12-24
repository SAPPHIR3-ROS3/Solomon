import { useEffect, useMemo, useState } from "react";
import { fetchLicenses, filterLicenses, isNamed, licenseGroups, type LicenseCatalog, type LicenseEntry } from "./catalog";
import "./licenses.css";

export function LicensesPage({ name = "" }: { name?: string }) {
  const [catalog, setCatalog] = useState<LicenseCatalog>();
  const [error, setError] = useState("");
  const [filter, setFilter] = useState(name);

  useEffect(() => {
    let cancelled = false;
    fetchLicenses().then(
      (loaded) => { if (!cancelled) setCatalog(loaded); },
      (failure: unknown) => { if (!cancelled) setError(failure instanceof Error ? failure.message : String(failure)); },
    );
    return () => { cancelled = true; };
  }, []);

  return (
    <section aria-label="Licenses" className="settings-models">
      <header className="settings-models-header"><h1>Licenses</h1></header>
      <div className="settings-models-content">
        <p className="settings-licenses-intro">Projects Solomon uses directly.</p>
        <label className="settings-models-search">
          <svg aria-hidden="true" viewBox="0 0 24 24"><circle cx="11" cy="11" r="6.5" /><path d="m16 16 4 4" /></svg>
          <input aria-label="Filter licenses" onChange={(event) => setFilter(event.target.value)} placeholder="Filter by project or license" type="search" value={filter} />
        </label>
        {error ? <p role="alert">{error}</p> : null}
        {!catalog && !error ? <p role="status">Loading licenses…</p> : null}
        {catalog ? <LicenseList catalog={catalog} filter={filter} opened={name} /> : null}
      </div>
    </section>
  );
}

export function LicenseList({ catalog, filter, opened }: { catalog: LicenseCatalog; filter: string; opened: string }) {
  const entries = useMemo(() => filterLicenses(catalog.entries, filter), [catalog, filter]);
  if (!entries.length) return <p role="status">No matching licenses.</p>;
  return licenseGroups.map((group) => {
    const members = entries.filter((entry) => entry.group === group.id);
    if (!members.length) return null;
    return (
      <section aria-label={group.title} className="settings-licenses-group" key={group.id}>
        <h2>{group.title} <span>{members.length}</span></h2>
        <ul>
          {members.map((entry) => (
            <LicenseRow
              entry={entry}
              initiallyOpen={Boolean(opened) && (entries.length === 1 || isNamed(entry, opened))}
              key={entry.name}
              text={catalog.texts[entry.text]}
            />
          ))}
        </ul>
      </section>
    );
  });
}

function LicenseRow({ entry, initiallyOpen, text }: { entry: LicenseEntry; initiallyOpen: boolean; text: string }) {
  const [open, setOpen] = useState(initiallyOpen);
  return (
    <li className="settings-license">
      <div className="settings-license-row">
        <div className="settings-license-name">
          <strong>{entry.name}</strong>
          <span>{entry.license}</span>
        </div>
        {entry.link ? <a aria-label={`Source of ${entry.name}`} href={entry.link} rel="noreferrer" target="_blank">Source</a> : null}
        <button aria-expanded={open} aria-label={`${open ? "Hide" : "Show"} license of ${entry.name}`} onClick={() => setOpen(!open)} type="button">
          {open ? "Hide license" : "Show license"}
        </button>
      </div>
      {open ? <pre tabIndex={0}>{text}</pre> : null}
    </li>
  );
}
