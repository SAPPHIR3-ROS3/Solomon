import { FolderIcon, FolderPlusIcon, GitUrlIcon, ChevronLeftIcon, ChevronRightIcon, CheckIcon, normalizeFolderPath, displayFolderPath, parentFolderPath, isAbsoluteFolderPath, isWindowsFolderPath, sameFolderPath, joinFolderPath, resolveFolderInputPath, folderInputDraft } from "./picker/support";
import { useEffect, useRef, useState } from "react";
import { createFilesystemFolder, fetchFilesystemDirectoryListing, type ProjectDirectoryEntry } from "./projects";
import type { LocalFolderSelection } from "./temporaryWorkspace";
import "./new-project-dialog.css";
import { GitCloneForm } from "./GitCloneForm";

type NewProjectDialogProps = {
  embedded?: boolean;
  onConfirmFiles?: (paths: string[]) => Promise<void>;
  repositoryName?: string;
  onRepositoryNameChange?: (name: string) => void;
  maxFolderRows?: number;
  folderOnly?: boolean;
  initialPath?: string;
  title?: string;
  isOpen: boolean;
  onConfirmLocalFolder: (selection: LocalFolderSelection) => void | Promise<void>;
  onClose: () => void;
};

const projectSources = [
  {
    description: "Open a project from a folder on the Solomon server",
    id: "local",
    label: "Local folder",
    icon: <FolderIcon />,
  },
  {
    description: "Clone a project from a remote repository ",
    id: "git",
    label: "Git URL",
    icon: <GitUrlIcon />,
  },
] as const;

export function NewProjectDialog({ isOpen, onConfirmLocalFolder, onClose, folderOnly = false, initialPath = "~", title, embedded = false, repositoryName = "", onRepositoryNameChange, maxFolderRows = 10, onConfirmFiles }: NewProjectDialogProps) {
  const filesOnly = Boolean(onConfirmFiles);
  const [selectedFiles, setSelectedFiles] = useState<string[]>([]);
  const [gitOpen, setGitOpen] = useState(false);
  const [activeSourceId, setActiveSourceId] = useState<string | null>(null);
  const [isFolderPickerOpen, setIsFolderPickerOpen] = useState(false);
  const [folderEntries, setFolderEntries] = useState<ProjectDirectoryEntry[]>([]);
  const [folderError, setFolderError] = useState("");
  const [folderPath, setFolderPath] = useState("~");
  const [homePath, setHomePath] = useState("");
  const [folderInput, setFolderInput] = useState("~");
  const [isFolderLoading, setIsFolderLoading] = useState(false);
  const [isConfirming, setIsConfirming] = useState(false);
  const [isCreatingFolder, setIsCreatingFolder] = useState(false);
  const [isFolderCreatePending, setIsFolderCreatePending] = useState(false);
  const [newFolderName, setNewFolderName] = useState("");
  const [createFolderError, setCreateFolderError] = useState("");
  const [query, setQuery] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const folderInputRef = useRef(folderInput);
  const onCloseRef = useRef(onClose);
  folderInputRef.current = folderInput;
  onCloseRef.current = onClose;
  const normalizedQuery = query.trim().toLowerCase();
  const visibleSources = projectSources.filter((source) => (
    !normalizedQuery
    || source.label.toLowerCase().includes(normalizedQuery)
    || source.description.toLowerCase().includes(normalizedQuery)
  ));

  useEffect(() => {
    if (!isOpen) return;
    setQuery("");
    setSelectedFiles([]);
    setGitOpen(false);
    setActiveSourceId(null);
    setFolderEntries([]);
    setFolderError("");
    setFolderPath(folderOnly || filesOnly ? initialPath : "~");
    setHomePath("");
    setFolderInput(folderOnly || filesOnly ? initialPath : "~");
    setIsFolderPickerOpen(folderOnly || filesOnly);
    setIsConfirming(false);
    setIsCreatingFolder(false);
    setNewFolderName("");
    setCreateFolderError("");
    searchRef.current?.focus();

    if (embedded) return;
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") onCloseRef.current();
    };
    window.addEventListener("keydown", closeOnEscape);
    return () => window.removeEventListener("keydown", closeOnEscape);
  }, [isOpen, folderOnly, filesOnly, initialPath, embedded]);

  useEffect(() => {
    if (!isOpen || !isFolderPickerOpen) return;
    const controller = new AbortController();
    setIsFolderLoading(true);
    setFolderError("");
    void fetchFilesystemDirectoryListing(folderPath, controller.signal)
      .then((listing) => {
        if (controller.signal.aborted) return;
        setHomePath(listing.homePath);
        setFolderEntries(listing.entries.filter((entry) => filesOnly || entry.isDirectory));
        if (folderPath === "~" || folderPath.startsWith("~/")) {
          const draft = folderInputDraft(folderInputRef.current, listing.path, listing.homePath);
          setFolderPath(draft.path);
          setQuery(draft.query);
          if (folderInputRef.current === folderPath || folderInputRef.current === "~") {
            setFolderInput(displayFolderPath(listing.path, listing.homePath));
          }
        }
      })
      .catch(() => {
        if (controller.signal.aborted) return;
        setFolderEntries([]);
        setFolderError(filesOnly ? "Unable to load files." : "Unable to load folders.");
      })
      .finally(() => {
        if (!controller.signal.aborted) setIsFolderLoading(false);
      });
    return () => controller.abort();
  }, [folderPath, isFolderPickerOpen, isOpen, filesOnly]);

  const visibleFolderEntries = folderEntries.filter((entry) => (
    !normalizedQuery || entry.name.toLowerCase().includes(normalizedQuery)
  ));
  const folderLocation = displayFolderPath(folderPath, homePath);
  const canGoUp = Boolean(folderPath && folderPath !== "~" && parentFolderPath(folderPath) !== folderPath);
  const folderListRowCount = Math.min(Math.max(visibleFolderEntries.length + (canGoUp ? 1 : 0), 1), maxFolderRows);
  const exactFolderMatch = query
    ? visibleFolderEntries.find((entry) => entry.name.toLowerCase() === query.trim().toLowerCase())
    : undefined;
  const folderSelectionPath = exactFolderMatch?.path ?? folderPath;
  const folderSelectionLabel = displayFolderPath(folderSelectionPath, homePath);

  function handleSearchChange(value: string) {
    if (!isFolderPickerOpen) {
      setQuery(value);
      return;
    }

    setFolderInput(value);
    const draft = folderInputDraft(value, folderPath, homePath);
    setFolderPath(draft.path);
    setQuery(draft.query);
  }

  function openLocalFolderPicker() {
    setActiveSourceId("local");
    setFolderEntries([]);
    setFolderError("");
    setFolderPath("~");
    setHomePath("");
    setFolderInput("~");
    setIsFolderPickerOpen(true);
    setQuery("");
  }

  function goBackFromFolderPicker() {
    setIsCreatingFolder(false);
    setCreateFolderError("");
    setIsFolderPickerOpen(false);
    setQuery("");
  }

  function goToParentFolder() {
    const parentPath = parentFolderPath(folderPath);
    if (parentPath === folderPath) return;
    setFolderPath(parentPath);
    setFolderInput(displayFolderPath(parentPath, homePath));
    setQuery("");
  }

  function openFolder(entry: ProjectDirectoryEntry) {
    if (!entry.isDirectory) {
      setSelectedFiles(current => current.includes(entry.path) ? current.filter(path => path !== entry.path) : [...current, entry.path]);
      return;
    }
    const path = normalizeFolderPath(entry.path);
    setFolderPath(path);
    setFolderInput(displayFolderPath(path, homePath));
    setQuery("");
  }

  function navigateToFolderInput() {
    const input = folderInput.trim();
    if (!input || input === "This PC") return;
    const targetPath = resolveFolderInputPath(input, folderPath, homePath);
    if (!targetPath) return;
    setFolderPath(targetPath);
    setFolderInput(displayFolderPath(targetPath, homePath));
    setQuery("");
  }

  async function createFolder() {
    const name = newFolderName.trim();
    if (isFolderCreatePending || isFolderLoading || !folderPath || !name) return;
    if (name === "." || name === ".." || /[/\\\0]/.test(name)) {
      setCreateFolderError("Enter a folder name without path separators.");
      return;
    }
    setIsFolderCreatePending(true);
    setCreateFolderError("");
    try {
      const entry = await createFilesystemFolder(folderPath, name);
      openFolder(entry);
      setIsCreatingFolder(false);
      setNewFolderName("");
    } catch (error) {
      setCreateFolderError(error instanceof Error ? error.message : "Unable to create folder.");
    } finally {
      setIsFolderCreatePending(false);
    }
  }

  async function confirmCurrentFolder() {
    if (filesOnly) {
      if (!selectedFiles.length || isConfirming) return;
      setIsConfirming(true);
      try { await onConfirmFiles?.(selectedFiles); onClose(); }
      catch (error) { setFolderError(error instanceof Error ? error.message : "Unable to attach files."); }
      finally { setIsConfirming(false); }
      return;
    }
    if (isConfirming || isFolderLoading || !folderSelectionPath || folderSelectionPath === "~") return;
    if (onRepositoryNameChange && (repositoryName === "." || repositoryName === ".." || /[/\\\0]/.test(repositoryName))) {
      setFolderError("Enter a folder name without path separators."); return;
    }
    const normalizedPath = normalizeFolderPath(folderSelectionPath);
    if (repositoryName && folderEntries.some((entry) => entry.name === repositoryName)) {
      setFolderError("A folder with this repository name already exists."); return;
    }
    const pathParts = normalizedPath.split("/").filter(Boolean);
    setIsConfirming(true);
    setFolderError("");
    try {
      await onConfirmLocalFolder({
        displayPath: displayFolderPath(normalizedPath, homePath),
        name: pathParts.at(-1) ?? (normalizedPath === "/" ? "/" : "Home"),
        path: repositoryName ? `${normalizedPath}/${repositoryName}` : normalizedPath,
      });
      if (embedded) setIsConfirming(false);
    } catch (error) {
      setFolderError(error instanceof Error ? error.message : "Unable to create project.");
      setIsConfirming(false);
    }
  }

  if (!isOpen) return null;

  const Container = embedded ? "div" : "section";
  return (
    <div
      aria-label={title ?? "Project source picker"}
      className={embedded ? "new-project-dialog-embedded" : "new-project-dialog-backdrop"}
      onPointerDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
      role="presentation"
    >
      <Container aria-label={title ?? "Project sources"} aria-modal={embedded ? undefined : true} className={embedded ? undefined : "new-project-dialog"} role={embedded ? undefined : "dialog"}>
        <div hidden={gitOpen} style={gitOpen ? { display: "none" } : undefined} className={`new-project-dialog-search${isFolderPickerOpen ? " is-folder-picker" : ""}`}>
          {isFolderPickerOpen && !embedded ? (
            <button aria-label={filesOnly ? "Close file picker" : folderOnly ? "Close folder picker" : "Back to project sources"} disabled={isFolderCreatePending} className="new-project-dialog-search-back" onClick={folderOnly || filesOnly ? onClose : goBackFromFolderPicker} type="button">
              <ChevronLeftIcon />
            </button>
          ) : null}
          <input
            aria-label={filesOnly ? "File path or search files" : isFolderPickerOpen ? "Folder path or search folders" : "Search project sources"}
            disabled={isFolderCreatePending}
            onChange={(event) => handleSearchChange(event.target.value)}
            onKeyDown={(event) => {
              if (isFolderPickerOpen && event.key === "Enter") {
                event.preventDefault();
                navigateToFolderInput();
              }
            }}
            placeholder={filesOnly ? "Type a path to filter files, then press Enter to open" : isFolderPickerOpen ? "Type a path to filter folders, then press Enter to open" : "Search project sources"}
            ref={searchRef}
            type={isFolderPickerOpen ? "text" : "search"}
            style={onRepositoryNameChange ? { flex: "0 1 auto", width: `${Math.max(folderInput.length + (folderInput.endsWith("/") ? 0 : 1), 1)}ch` } : undefined}
            value={isFolderPickerOpen ? onRepositoryNameChange && !folderInput.endsWith("/") ? `${folderInput}/` : folderInput : query}
          />
          {onRepositoryNameChange ? <span className="git-clone-path-suffix"><input aria-label="Destination folder name" disabled={isConfirming} value={repositoryName} style={{ width: `${Math.max(repositoryName.length, 1)}ch` }} onChange={(event) => onRepositoryNameChange(event.target.value)} onKeyDown={(event) => { if (event.key === "Enter") { event.preventDefault(); void confirmCurrentFolder(); } }} />{repositoryName ? <button className="git-clone-name-clear" aria-label="Clear destination folder name" disabled={isConfirming} type="button" onClick={(event) => { onRepositoryNameChange(""); event.currentTarget.parentElement?.querySelector("input")?.focus(); }}>×</button> : null}</span> : null}
          {isFolderPickerOpen ? (
            <button aria-label={filesOnly ? `Attach selected files (${selectedFiles.length})` : `Use folder ${folderSelectionLabel}`} className="new-project-dialog-search-confirm" disabled={isConfirming || isFolderCreatePending || isFolderLoading || (filesOnly ? !selectedFiles.length : !folderSelectionPath || folderSelectionPath === "~")} onClick={() => void confirmCurrentFolder()} title={filesOnly ? "Attach selected files" : "Use this folder"} type="button">
              <CheckIcon />
            </button>
          ) : null}
        </div>

        {gitOpen ? <GitCloneForm onConfirm={onConfirmLocalFolder} onBack={() => setGitOpen(false)} /> : isFolderPickerOpen ? (
          <div className="new-project-dialog-folder-picker">
            <div
              aria-label={`${filesOnly ? "Files" : "Folders"} in ${folderLocation}`}
              className="new-project-dialog-folder-list"
              role="list"
              style={{ height: `${(embedded ? maxFolderRows : folderListRowCount) * 44}px` }}
            >
              {canGoUp ? (
                <button aria-label="Go to parent folder" disabled={isFolderCreatePending} className="new-project-dialog-folder-row" onClick={goToParentFolder} type="button">
                  <span aria-hidden="true" className="new-project-dialog-folder-icon"><ChevronLeftIcon /></span>
                  <span>..</span>
                  <ChevronRightIcon />
                </button>
              ) : null}
              {isFolderLoading ? (
                <p className="new-project-dialog-folder-message">{filesOnly ? "Loading files…" : "Loading folders…"}</p>
              ) : folderError ? (
                <p className="new-project-dialog-folder-message is-error">{folderError}</p>
              ) : visibleFolderEntries.length ? visibleFolderEntries.map((entry) => (
                <button className="new-project-dialog-folder-row" aria-pressed={filesOnly && !entry.isDirectory ? selectedFiles.includes(entry.path) : undefined} disabled={isFolderCreatePending || isConfirming} key={entry.path} onClick={() => openFolder(entry)} type="button">
                  <span aria-hidden="true" className="new-project-dialog-folder-icon">{entry.isDirectory ? <FolderIcon /> : selectedFiles.includes(entry.path) ? <CheckIcon /> : <span>□</span>}</span>
                  <span>{entry.name}</span>
                  {entry.isDirectory ? <ChevronRightIcon /> : null}
                </button>
              )) : (
                <p className="new-project-dialog-folder-message">No {filesOnly ? "files" : "folders"} match “{query}”.</p>
              )}
            </div>
            <div className="new-project-dialog-folder-footer" style={filesOnly ? {display: "none"} : undefined}>
              {isCreatingFolder ? (
                <form className="new-project-dialog-create-form" onSubmit={(event) => { event.preventDefault(); void createFolder(); }}>
                  <input aria-label="New folder name" autoFocus disabled={isFolderCreatePending} onChange={(event) => setNewFolderName(event.target.value)} placeholder="Folder name" value={newFolderName} />
                  <button disabled={isFolderCreatePending || isFolderLoading || !folderPath || !newFolderName.trim()} type="submit">{isFolderCreatePending ? "Creating…" : "Create"}</button>
                  <button disabled={isFolderCreatePending} onClick={() => { setIsCreatingFolder(false); setCreateFolderError(""); }} type="button">Cancel</button>
                </form>
              ) : (
                <button className="new-project-dialog-folder-row" disabled={isFolderLoading || isConfirming || !folderPath || folderPath === "~"} onClick={() => { setNewFolderName(query); setCreateFolderError(""); setIsCreatingFolder(true); }} type="button">
                  <span aria-hidden="true" className="new-project-dialog-folder-icon"><FolderPlusIcon /></span>
                  <span>Create folder</span>
                </button>
              )}
              {createFolderError ? <p className="new-project-dialog-folder-message is-error" role="alert">{createFolderError}</p> : null}
            </div>
          </div>
        ) : (
          <>
            <span className="new-project-dialog-sources-label">PROJECT SOURCE</span>
            <div aria-label="Project sources" className="new-project-dialog-sources" role="list">
              {visibleSources.length ? visibleSources.map((source) => (
                <button
                  className={`new-project-dialog-source${activeSourceId === source.id ? " is-active" : ""}`}

                  key={source.id}
                  onClick={source.id === "local" ? openLocalFolderPicker : () => setGitOpen(true)}
                  onPointerEnter={() => setActiveSourceId(source.id)}
                  type="button"
                >
                  <span aria-hidden="true" className="new-project-dialog-source-icon">{source.icon}</span>
                  <span className="new-project-dialog-source-copy">
                    <strong>{source.label}</strong>
                    <span>{source.description}</span>
                  </span>
                </button>
              )) : (
                <p className="new-project-dialog-empty">No project sources match “{query}”.</p>
              )}
            </div>
          </>
        )}
      </Container>
    </div>
  );
}
