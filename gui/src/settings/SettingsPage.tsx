import { lazy, Suspense, useEffect, useState } from "react";
import { prefetchProviderQuotas } from "../projects/projects";
import { AdvancedSettings } from "./AdvancedSettings";
import { NavigationPerformanceSettings } from "./NavigationPerformanceSettings";
import { GeneralSettings } from "./GeneralSettings";
import { ProgrammingLanguages } from "../programming/Settings";
import { ProjectsSettings } from "./ProjectsSettings";
import { NetworkSettings } from "./NetworkSettings";
import { AccessSettings, accessSettingsMatch } from "./AccessSettings";
import { prefetchDeviceLinks } from "./DeviceLinks";
import { ChatSettings } from "./ChatSettings";
import { forgetRequestedLicense, requestedLicense } from "./location";
import "./layout.css";

export { hideSettings, isSettingsPath, showSettings, subscribeSettingsLocation } from "./location";

const ModelsPage = lazy(() => import("./ModelsPage").then(module => ({ default: module.ModelsPage })));

// DocsViewer embeds the full manual; keep it out of the home/settings startup.
const DocsViewer = lazy(() => import("./DocsViewer").then(module => ({ default: module.DocsViewer })));
const LicensesPage = lazy(() => import("./licenses/LicensesPage").then(module => ({ default: module.LicensesPage })));

type SettingsPageProps = {
  onHome: () => void;
};

type SettingsSection = "programming-languages" | "network" | "access" | "general" | "projects" | "chat" | "models" | "advanced" | "docs" | "licenses";

export function SettingsPage({ onHome }: SettingsPageProps) {
  const [query, setQuery] = useState("");
  const [license] = useState(requestedLicense);
  const [section, setSection] = useState<SettingsSection>(license === null ? "general" : "licenses");
  const isSearching = query.trim().length > 0;
  const accessPage = isSearching ? accessSettingsMatch(query) : undefined;

  useEffect(() => {
    forgetRequestedLicense();
    prefetchProviderQuotas();
    prefetchDeviceLinks();
  }, []);

  return (
    <section aria-label="Settings" className="settings-page">
      <aside aria-label="Settings navigation" className="settings-sidebar">
        <button aria-label="Go to home" className="side-panel-wordmark settings-wordmark" onClick={onHome} type="button">
          SOLOMON
        </button>
        <div aria-hidden="true" className="settings-sidebar-head" />

        <label className="settings-search">
          <SearchIcon />
          <input
            aria-label="Search settings"
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Search Settings"
            type="search"
            value={query}
          />
        </label>

        <nav aria-label="Settings sections" className="settings-navigation">
          <button
            aria-current={section === "general" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => setSection("general")}
            type="button"
          >
            <GeneralIcon />
            <span>General</span>
          </button>
          <button
            aria-current={section === "projects" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => setSection("projects")}
            type="button"
          >
            <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" /></svg>
            <span>Projects</span>
          </button>
          <button
            aria-current={section === "chat" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => setSection("chat")}
            type="button"
          >
            <ChatIcon />
            <span>Chat</span>
          </button>
          <button
            aria-current={section === "models" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => setSection("models")}
            type="button"
          >
            <ModelsIcon />
            <span>Models</span>
          </button>
          <button
            aria-current={section === "network" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => setSection("network")}
            type="button"
          >
            <NetworkIcon />
            <span>Network</span>
          </button>
          <button
            aria-current={section === "access" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => { setQuery(""); setSection("access"); }}
            type="button"
          >
            <svg aria-hidden="true" viewBox="0 0 24 24">
              <rect x="5" y="10" width="14" height="11" rx="2" />
              <path d="M8 10V7a4 4 0 0 1 8 0v3m-4 4v3" />
            </svg>
            <span>Access</span>
          </button>
          <button aria-current={section === "programming-languages" ? "page" : undefined} className="settings-section-link" onClick={() => setSection("programming-languages")} type="button">
            <svg aria-hidden="true" viewBox="0 0 24 24"><path d="m8 6-6 6 6 6m8-12 6 6-6 6M14 3l-4 18" /></svg><span>Programming Languages</span>
          </button>
          <button
            aria-current={section === "advanced" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => setSection("advanced")}
            type="button"
          >
            <AdvancedIcon />
            <span>Advanced</span>
          </button>
          <button
            aria-current={section === "docs" ? "page" : undefined}
            className={`settings-docs-link${section === "docs" ? " is-active" : ""}`}
            onClick={() => setSection("docs")}
            type="button"
          >
            <DocsIcon />
            <span>Docs</span>
          </button>
          <button
            aria-current={section === "licenses" ? "page" : undefined}
            className="settings-section-link"
            onClick={() => { setQuery(""); setSection("licenses"); }}
            type="button"
          >
            <LicensesIcon />
            <span>Licenses</span>
          </button>
        </nav>

        <div className="settings-sidebar-footer">
          <button aria-label="Back to home" className="settings-back" onClick={onHome} type="button">
            <BackIcon />
            <span>Back</span>
          </button>
        </div>
      </aside>

      <main aria-label="Settings content" className="settings-main">
        {isSearching || section === "network" ? <NetworkSettings query={query} /> : null}
        {accessPage || (!isSearching && section === "access")
          ? <AccessSettings initialPage={accessPage} key={accessPage} />
          : null}
        {isSearching || section === "programming-languages" ? <ProgrammingLanguages query={query} /> : null}
        {isSearching || section === "general" ? <GeneralSettings query={query} /> : null}
        {isSearching || section === "projects" ? <ProjectsSettings query={query} /> : null}
        {isSearching || section === "chat" ? <ChatSettings query={query} /> : null}
        {isSearching || section === "advanced" ? <AdvancedSettings query={query} /> : null}
        {isSearching || section === "advanced" ? <NavigationPerformanceSettings query={query} /> : null}
        {!isSearching && section === "models" ? (
          <Suspense fallback={<p role="status">Loading models…</p>}><ModelsPage /></Suspense>
        ) : null}
        {!isSearching && section === "docs" ? (
          <Suspense fallback={<p role="status">Loading documentation…</p>}><DocsViewer /></Suspense>
        ) : null}
        {(isSearching ? "licenses third-party open source projects libraries".includes(query.trim().toLowerCase()) : section === "licenses") ? (
          <Suspense fallback={<p role="status">Loading licenses…</p>}><LicensesPage name={license ?? ""} /></Suspense>
        ) : null}
      </main>
    </section>
  );
}

function ChatIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M7 4h10a4 4 0 0 1 4 4v6a4 4 0 0 1-4 4H9l-5 3v-4a4 4 0 0 1-1-3V8a4 4 0 0 1 4-4Z" />
      <path d="M7 9h10M7 13h6" />
    </svg>
  );
}

function BackIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M19 12H5M11 6l-6 6 6 6" />
    </svg>
  );
}

function SearchIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <circle cx="11" cy="11" r="6.5" />
      <path d="m16 16 4 4" />
    </svg>
  );
}

function DocsIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20" />
      <path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2Z" />
    </svg>
  );
}

function LicensesIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M12 4v16M7 20h10M5 7h14M5 7l-3 7a3.2 3.2 0 0 0 6 0Zm14 0-3 7a3.2 3.2 0 0 0 6 0Z" />
    </svg>
  );
}

function ModelsIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M4 6h16M4 12h16M4 18h16" />
      <circle cx="9" cy="6" r="2" />
      <circle cx="15" cy="12" r="2" />
      <circle cx="11" cy="18" r="2" />
    </svg>
  );
}

function NetworkIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <rect x="8" y="3" width="8" height="6" rx="1.5" />
      <path d="M12 9v4M5 17v-4h14v4" />
      <rect x="2" y="17" width="6" height="4" rx="1" />
      <rect x="16" y="17" width="6" height="4" rx="1" />
    </svg>
  );
}

function AdvancedIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M14.7 6.3a5.5 5.5 0 0 0-7 7L3 18a2.1 2.1 0 0 0 3 3l4.7-4.7a5.5 5.5 0 0 0 7-7L14 13l-3-3 3.7-3.7Z" />
    </svg>
  );
}

function GeneralIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <rect x="3" y="3" width="7" height="7" rx="1.5" />
      <rect x="14" y="3" width="7" height="7" rx="1.5" />
      <rect x="3" y="14" width="7" height="7" rx="1.5" />
      <rect x="14" y="14" width="7" height="7" rx="1.5" />
    </svg>
  );
}
