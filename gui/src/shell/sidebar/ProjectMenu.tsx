import { copyText } from "../../chat/chatClipboard";
import type { Project } from "../../projects/projects";

type ProjectMenuProps = {
  onClose: () => void;
  onRemove: (removeData: boolean) => void;
  onRename: () => void;
  project: Project;
  x: number;
  y: number;
};

export function ProjectMenu({ onClose, onRemove, onRename, project, x, y }: ProjectMenuProps) {
  return (
    <div
      aria-label={`Actions for ${project.name}`}
      className="project-context-menu"
      onPointerDown={(event) => event.stopPropagation()}
      role="menu"
      style={{ left: x, top: y }}
    >
      <button onClick={() => { onRename(); onClose(); }} role="menuitem" type="button">
        Rename
      </button>
      <button onClick={() => { void copyText(project.path); onClose(); }} role="menuitem" type="button">
        Copy absolute path
      </button>
      <div className="project-context-menu-divider" role="separator" />
      <button onClick={() => { onRemove(false); onClose(); }} role="menuitem" type="button">
        Remove from sidebar
      </button>
      <button className="is-danger" onClick={() => { onRemove(true); onClose(); }} role="menuitem" type="button">
        Remove from disk
      </button>
    </div>
  );
}
