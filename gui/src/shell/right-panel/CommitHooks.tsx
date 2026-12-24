import { useState } from "react";
import type { ProjectCommitHook, ProjectDirectoryEntry } from "../../projects/projects";

const hookMoments: Record<string, string> = {
  "commit-msg": "Before commit",
  "husky": "Shared loader",
  "post-commit": "After commit",
  "pre-commit": "Before commit",
  "prepare-commit-msg": "Before commit",
};

type CommitHooksProps = {
  hooks: ProjectCommitHook[];
  onOpenFile?: (entry: ProjectDirectoryEntry) => void;
};

export function CommitHooks({ hooks, onOpenFile }: CommitHooksProps) {
  const [previewPath, setPreviewPath] = useState("");

  function openHook(hook: ProjectCommitHook) {
    if (hook.project && onOpenFile) onOpenFile({ isDirectory: false, name: hook.path.split("/").pop() ?? hook.path, path: hook.path });
    else setPreviewPath((current) => current === hook.path ? "" : hook.path);
  }

  return (
    <div aria-label="Commit hooks" className="right-side-panel-commit-hooks" role="note">
      <strong>This commit runs these hooks outside the sandbox:</strong>
      <ul>
        {hooks.map((hook) => (
          <li key={hook.path}>
            <span>{hookMoments[hook.name] ?? "During commit"} · {hook.name}</span>
            <button aria-expanded={hook.project ? undefined : previewPath === hook.path} onClick={() => openHook(hook)} title={hook.path} type="button">{hook.path}</button>
            {previewPath === hook.path ? <pre>{hook.content || "No preview available."}</pre> : null}
          </li>
        ))}
      </ul>
    </div>
  );
}
