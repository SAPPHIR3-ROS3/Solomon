import { ChatAttachment } from "../chat/references";
import { NewProjectDialog } from "../projects/NewProjectDialog";
import { attachmentKind, attachmentLimitError, normalizeAttachment, readNativeAttachments } from "./attachments";
import { reportGUIError } from "../diagnostics";
import { useTextHistory } from "./useTextHistory";
import { overlayTags, insertImageTags, removeImageTag, jumpAcrossImageTag, imageAtCursor, snapSelectionOutsideImageTag, positionImageTags, pickerPositionFor, resizeInput, type ImageTagPosition } from "./atMention/helpers";
import { Toolbar, useLightboxTools } from "./atMention/Toolbar";
import { useImageDrop } from "./atMention/useImageDrop";
import { useEffect, useEffectEvent, useId, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { ImageLightbox } from "./ImageLightbox";
import { currentDialog } from "../shell/surfaces/store";
import { clipboardImageFiles, readNativeClipboardImage } from "./clipboardImages";
import { notifyError } from "../notifications/store";
import type { ComposerImageAttachment, ComposerTerminalClip } from "../chat/composerTypes";
import { fetchProjectAtMentionSuggestions, type ProjectAtMentionSuggestion } from "../projects/projects";
import { fetchProjectSlashCommands, getCachedProjectSlashCommands } from "../projects/projects";
import { suggestionContext, insertSuggestion, type SuggestionContext } from "./composerSuggestions";
import { nativeBindings } from "../platform";

export type { ComposerImageAttachment } from "../chat/composerTypes";

type AtMentionInputProps = {
  "aria-label": string;
  className?: string;
  onChange: (value: string) => void;
  onKeyDown?: (event: KeyboardEvent<HTMLTextAreaElement>) => void;
  placeholder?: string;
  clips?: ComposerTerminalClip[];
  images?: ComposerImageAttachment[];
  onClipsChange?: (clips: ComposerTerminalClip[]) => void;
  onImagesChange?: (images: ComposerImageAttachment[]) => void;
  projectID?: string;
  suggestion?: string;
  value: string;
};

type InputSuggestion = ProjectAtMentionSuggestion & { description?: string };
const emptySuggestions: InputSuggestion[] = [];
const nativeFieldSizing = typeof CSS !== "undefined" && CSS.supports("field-sizing", "content");

const opensPreview = (image: ComposerImageAttachment) => image.kind !== "file" && image.kind !== "video";

export function AtMentionInput({ "aria-label": ariaLabel, className = "", clips = [], images = [], onChange, onClipsChange, onImagesChange, onKeyDown, placeholder, projectID, suggestion = "", value }: AtMentionInputProps) {
  const pickerID = useId();
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const textHistory = useTextHistory({ inputRef, value, images, clips, onChange, onImagesChange, onClipsChange });
  const shellRef = useRef<HTMLDivElement>(null);
  const requestRef = useRef(0);
  const nextImageIDRef = useRef(Math.max(-1, ...images.map(image => image.id)) + 1);
  const [attachmentPickerOpen, setAttachmentPickerOpen] = useState(false);
  const recoveredImageIDsRef = useRef(new Set<number>());
  const pasteRequestRef = useRef(0);
  const latestComposerRef = useRef({ attach: (files: File[], clipboard = false) => attachImages(files, clipboard), value, images });
  latestComposerRef.current = { attach: (files, clipboard = false) => attachImages(files, clipboard), value, images };
  const [suggestions, setSuggestions] = useState<InputSuggestion[]>(emptySuggestions);
  const [selected, setSelected] = useState(0);
  const [pickerPosition, setPickerPosition] = useState<{ left: number; top: number } | null>(null);
  const [imageTagPositions, setImageTagPositions] = useState<ImageTagPosition[]>([]);
  const [selectedImageID, setSelectedImageID] = useState<number | null>(null);
  const [isDraggingImages, setIsDraggingImages] = useState(false);
  const canAttachImages = Boolean(onImagesChange);
  const lightboxTools = useLightboxTools();
  const { isColorPaletteOpen, selectedTool, selectedSketchTool, selectedEraserTool, selectedSelectionTool, textSize, selectedToolColor } = lightboxTools;
  const contextRef = useRef<SuggestionContext | null>(null);
  const [dismissedPrompt, setDismissedPrompt] = useState("");
  const offeredPrompt = value || suggestion === dismissedPrompt ? "" : suggestion;
  const selectedImage = images.find((image) => image.id === selectedImageID);
  const previewAttachments = images.filter(image => !image.hidePreview);
  const previewImages = previewAttachments.filter(opensPreview);
  const selectedImageIndex = previewImages.findIndex((image) => image.id === selectedImageID);
  const hasTags = images.length > 0 || clips.length > 0;
  const reposition = useEffectEvent(() => {
    if (!nativeFieldSizing) resizeInput(inputRef.current);
    setImageTagPositions(positionImageTags(inputRef.current, value, overlayTags(images, clips)));
  });

  useImageDrop({ canAttachImages, shellRef, latestComposerRef, pasteRequestRef, setIsDraggingImages });

  useEffect(() => {
    requestRef.current += 1;
    setSuggestions([]);
    setSelected(0);
    contextRef.current = null;
    void fetchProjectSlashCommands(projectID, "").catch((error: unknown) => reportGUIError(error, "autocomplete"));
  }, [projectID]);

  useLayoutEffect(() => {
    if (!value) {
      requestRef.current += 1;
      contextRef.current = null;
      setSuggestions([]);
    }
  }, [value]);

  useEffect(() => {
    shellRef.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
  }, [selected]);

  useLayoutEffect(() => {
    const context = contextRef.current;
    if (suggestions.length && context) {
      setPickerPosition(pickerPositionFor(inputRef.current, shellRef.current, context.start));
    }
  }, [suggestions, value]);

  useLayoutEffect(() => {
    const input = inputRef.current;
    if ((images.length || clips.length) && input && document.activeElement !== input) input.focus();
    if (!nativeFieldSizing) resizeInput(input);
    setImageTagPositions(positionImageTags(input, value, overlayTags(images, clips)));
  }, [clips, images, value]);

  useEffect(() => {
    if (nativeFieldSizing && !hasTags) return;
    let width = inputRef.current?.clientWidth;
    let frame = 0;
    const sizing = new ResizeObserver(() => {
      const nextWidth = inputRef.current?.clientWidth;
      if (nextWidth === width) return;
      width = nextWidth;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => reposition());
    });
    const onFontsLoaded = () => reposition();
    if (shellRef.current) sizing.observe(shellRef.current);
    document.fonts.addEventListener("loadingdone", onFontsLoaded);
    return () => {
      sizing.disconnect();
      cancelAnimationFrame(frame);
      document.fonts.removeEventListener("loadingdone", onFontsLoaded);
    };
  }, [hasTags]);

  useEffect(() => {
    if (selectedImageID !== null && !selectedImage) setSelectedImageID(null);
  }, [selectedImage, selectedImageID]);

  useEffect(() => {
    if (selectedImageID === null) return;
    const previousOverflow = document.body.style.overflow;
    const closeOnEscape = (event: globalThis.KeyboardEvent) => {
      if (currentDialog()) return;
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        setSelectedImageID(null);
        return;
      }
      if (images.length > 1 && (event.key === "ArrowLeft" || event.key === "ArrowRight")) {
        event.preventDefault();
        event.stopPropagation();
        moveSelectedImage(event.key === "ArrowLeft" ? -1 : 1);
        return;
      }
      event.preventDefault();
      event.stopPropagation();
    };
    document.body.style.overflow = "hidden";
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    document.addEventListener("keydown", closeOnEscape, true);
    return () => {
      document.body.style.overflow = previousOverflow;
      document.removeEventListener("keydown", closeOnEscape, true);
    };
  }, [images, selectedImageID]);

  function updateSuggestions(nextValue: string, cursor: number) {
    const context = suggestionContext(nextValue, cursor);
    const previousContext = contextRef.current;
    contextRef.current = context;
    const request = ++requestRef.current;
    if (!context || (context.kind === "file" && !projectID)) {
      setSuggestions(emptySuggestions);
      setSelected(0);
      setPickerPosition(null);
      return;
    }
    if (previousContext?.kind !== context.kind || previousContext.query !== context.query) {
      setSuggestions([]);
      setSelected(0);
    }
    if (context.kind === "command") {
      const cached = getCachedProjectSlashCommands(projectID, context.query);
      if (cached) setSuggestions(cached.map((command) => ({ ...command, path: command.tag, isDirectory: false })));
    }
    const loadSuggestions = context.kind === "command"
      ? fetchProjectSlashCommands(projectID, context.query).then((commands) => commands.map((command) => ({ ...command, path: command.tag, isDirectory: false })))
      : fetchProjectAtMentionSuggestions(projectID!, context.query);
    void loadSuggestions
      .then((next) => {
        if (request !== requestRef.current) return;
        setSuggestions(next);
        setSelected(0);
      })
      .catch(() => {
        if (request === requestRef.current) setSuggestions([]);
      });
  }

  function selectSuggestion(suggestion: InputSuggestion) {
    const input = inputRef.current;
    const context = contextRef.current;
    if (!input || !context) return;
    const insertion = insertSuggestion(value, context, suggestion.tag);
    const nextValue = insertion.value;
    const nextCursor = insertion.cursor;
    onChange(nextValue);
    contextRef.current = null;
    setSuggestions([]);
    setPickerPosition(null);
    requestRef.current += 1;
    requestAnimationFrame(() => {
      input.focus();
      input.setSelectionRange(nextCursor, nextCursor);
    });
  }

  function acceptPrompt() {
    const input = inputRef.current;
    if (!input) return;
    textHistory.capture();
    textHistory.record(offeredPrompt, input, "insertReplacementText");
    onChange(offeredPrompt);
    requestAnimationFrame(() => {
      input.focus();
      input.setSelectionRange(offeredPrompt.length, offeredPrompt.length);
    });
  }

  function pasteImages(event: React.ClipboardEvent<HTMLTextAreaElement>) {
    if (!onImagesChange) return;
    const files = clipboardImageFiles(event.clipboardData);
    if (files.length) {
      pasteRequestRef.current += 1;
      event.preventDefault();
      attachImages(files, true);
    } else if (event.clipboardData.getData("text/plain")) {
      pasteRequestRef.current += 1;
    } else {
      pasteNativeImage();
    }
  }

  function pasteNativeImage() {
    if (!onImagesChange || !nativeBindings()?.ServerBridge?.ClipboardImage) return;
    const request = ++pasteRequestRef.current;
    const composer = latestComposerRef.current;
    void readNativeClipboardImage().then((files) => {
      if (request !== pasteRequestRef.current || !inputRef.current ||
          composer.value !== latestComposerRef.current.value || composer.images !== latestComposerRef.current.images) return;
      latestComposerRef.current.attach(files, true);
    }).catch((error: unknown) => {
      if (request === pasteRequestRef.current) notifyError(`Unable to paste image: ${String(error)}`);
    });
  }

  function attachImages(files: File[], clipboard = false) {
    files = files.map(normalizeAttachment);
    if (!files.length || !onImagesChange) return;
    const limitError = attachmentLimitError([...images.map(image => ({ kind: image.kind ?? "image", size: image.blob?.size ?? 0 })), ...files.map(file => ({ kind: attachmentKind(file), size: file.size }))]);
    if (limitError) { notifyError(limitError); return; }
    const pasted = files.map((file) => {
      const id = nextImageIDRef.current++;
      const kind = attachmentKind(file);
      const isChat = file instanceof ChatAttachment;
      return { blob: file, hidePreview: isChat, kind, id, name: file.name || `image-${id}.png`, tag: clipboard && kind === "image" ? `[img-${id}]` : `[${kind !== "file" ? "img" : isChat ? "chat" : "file"}-${id}: ${(file.name || `image-${id}.png`).replace(/[\[\]\r\n]/g, "_")}]`, url: URL.createObjectURL(file) };
    });
    if (!pasted.length) return;
    const input = inputRef.current;
    const start = input?.selectionStart ?? value.length;
    const end = input?.selectionEnd ?? start;
    const insertion = insertImageTags(value, start, end, pasted.map((image) => image.tag));
    onChange(insertion.value);
    onImagesChange([...images, ...pasted]);
    input?.focus();
    input?.setSelectionRange(insertion.cursor, insertion.cursor);
    requestAnimationFrame(() => {
      input?.focus();
      input?.setSelectionRange(insertion.cursor, insertion.cursor);
    });
  }

  function removeImage(image: ComposerImageAttachment) {
    const removal = removeImageTag(value, image.tag);
    onChange(removal.value);
    if (image.id < 0) onClipsChange?.(clips.filter((clip) => clip.tag !== image.tag));
    else onImagesChange?.(images.filter((candidate) => candidate.id !== image.id));
    requestAnimationFrame(() => {
      inputRef.current?.focus();
      inputRef.current?.setSelectionRange(removal.cursor, removal.cursor);
    });
  }

  function refreshImageSource(image: ComposerImageAttachment) {
    if (!image.blob || recoveredImageIDsRef.current.has(image.id)) return;
    recoveredImageIDsRef.current.add(image.id);
    const url = URL.createObjectURL(image.blob);
    onImagesChange?.(images.map((candidate) => candidate.id === image.id ? { ...candidate, url } : candidate));
  }

  function moveSelectedImage(offset: number) {
    if (previewImages.length < 2 || selectedImageIndex < 0) return;
    const nextIndex = (selectedImageIndex + offset + previewImages.length) % previewImages.length;
    setSelectedImageID(previewImages[nextIndex].id);
  }

  function removeImageFromKeyboard(image: ComposerImageAttachment, event: KeyboardEvent<HTMLTextAreaElement>) {
    event.preventDefault();
    textHistory.capture();
    textHistory.record(removeImageTag(value, image.tag).value, event.currentTarget, "deleteContent");
    removeImage(image);
  }

  return (
    <>
    <div className={`at-mention-input-shell${isDraggingImages ? " is-image-drop-target" : ""}`} ref={shellRef}>
      {previewAttachments.length ? (
        <div aria-label="Attachments" className="composer-image-previews">
          {previewAttachments.map((image) => (
            <figure
              className="composer-image-preview"
              key={image.id}
              onClick={() => { if (opensPreview(image)) setSelectedImageID(image.id); }}
              onKeyDown={(event) => {
                if (opensPreview(image) && (event.key === "Enter" || event.key === " ")) {
                  event.preventDefault();
                  setSelectedImageID(image.id);
                }
              }}
              role={opensPreview(image) ? "button" : "group"}
              tabIndex={opensPreview(image) ? 0 : undefined}
            >
              {image.kind === "file" ? <span className="composer-file-preview" title={image.name}>{image.name}</span> : image.kind === "video" ? <video aria-label={`Video ${image.name}`} muted playsInline preload="metadata" src={image.url} title={image.name} /> : <img alt={`Open preview of ${image.name}`} onError={() => refreshImageSource(image)} src={image.url} />}
              <button
                aria-label={`Remove ${image.name}`}
                className="composer-image-remove"
                onMouseDown={(event) => {
                  event.preventDefault();
                  removeImage(image);
                }}
                onClick={(event) => event.stopPropagation()}
                title="Remove attachment"
                type="button"
              >
                <RemoveImageIcon />
              </button>
            </figure>
          ))}
        </div>
      ) : null}
      <div className="composer-textarea">
        <textarea
          data-text-history="local"
          aria-label={ariaLabel}
          aria-autocomplete="list"
          aria-controls={suggestions.length ? pickerID : undefined}
          aria-activedescendant={suggestions.length ? `${pickerID}-${selected}` : undefined}
          className={`${className} at-mention-input`.trim()}
          onChange={(event) => {
            const nextValue = event.target.value;
            textHistory.record(nextValue, event.currentTarget, (event.nativeEvent as InputEvent).inputType ?? "");
            onChange(nextValue);
            const remainingImages = images.filter((image) => nextValue.includes(image.tag));
            if (remainingImages.length !== images.length) onImagesChange?.(remainingImages);
            const remainingClips = clips.filter((clip) => nextValue.includes(clip.tag));
            if (remainingClips.length !== clips.length) onClipsChange?.(remainingClips);
            updateSuggestions(nextValue, event.target.selectionStart ?? nextValue.length);
          }}
          onClick={(event) => {
            updateSuggestions(value, event.currentTarget.selectionStart ?? value.length);
          }}
          onFocus={(event) => {
            updateSuggestions(value, event.currentTarget.selectionStart ?? value.length);
          }}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing || event.nativeEvent.keyCode === 229) return;
            if (textHistory.keyDown(event)) { requestRef.current += 1; setSuggestions([]); contextRef.current = null; return; }
            if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === "v") pasteNativeImage();
            if (suggestions.length) {
              if (event.key === "ArrowDown") { event.preventDefault(); setSelected((current) => Math.min(current + 1, suggestions.length - 1)); return; }
              if (event.key === "ArrowUp") { event.preventDefault(); setSelected((current) => Math.max(current - 1, 0)); return; }
              if (event.key === "Tab" || (event.key === "Enter" && !event.shiftKey)) {
                event.preventDefault();
                selectSuggestion(suggestions[selected]);
                return;
              }
              if (event.key === "Escape") { event.preventDefault(); requestRef.current += 1; setSuggestions([]); contextRef.current = null; return; }
            }
            if (offeredPrompt && !event.shiftKey && !event.ctrlKey && !event.metaKey && !event.altKey) {
              if (event.key === "Tab" || event.key === "ArrowRight") { event.preventDefault(); acceptPrompt(); return; }
              if (event.key === "Escape") { event.preventDefault(); setDismissedPrompt(offeredPrompt); return; }
            }
            const input = event.currentTarget;
            if (input.selectionStart === input.selectionEnd) {
              const cursor = input.selectionStart;
              if (event.key === "ArrowLeft") {
                const nextCursor = jumpAcrossImageTag(value, overlayTags(images, clips), cursor, "left");
                if (nextCursor !== null) { event.preventDefault(); input.setSelectionRange(nextCursor, nextCursor); return; }
              }
              if (event.key === "ArrowRight") {
                const nextCursor = jumpAcrossImageTag(value, overlayTags(images, clips), cursor, "right");
                if (nextCursor !== null) { event.preventDefault(); input.setSelectionRange(nextCursor, nextCursor); return; }
              }
              if (event.key === "Backspace") {
                const image = imageAtCursor(value, overlayTags(images, clips), cursor, "left");
                if (image) { removeImageFromKeyboard(image, event); return; }
              }
              if (event.key === "Delete") {
                const image = imageAtCursor(value, overlayTags(images, clips), cursor, "right");
                if (image) { removeImageFromKeyboard(image, event); return; }
              }
            }
            onKeyDown?.(event);
          }}
          onPaste={pasteImages}
          onKeyUp={(event) => {
            if (["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) updateSuggestions(value, event.currentTarget.selectionStart);
          }}
          onScroll={() => {
            setImageTagPositions(positionImageTags(inputRef.current, value, overlayTags(images, clips)));
          }}
          onSelect={(event) => {
            snapSelectionOutsideImageTag(event.currentTarget, value, overlayTags(images, clips));
          }}
          onBlur={() => { requestRef.current += 1; setSuggestions([]); contextRef.current = null; }}
          placeholder={offeredPrompt || placeholder}
          ref={inputRef}
          rows={1}
          value={value}
        />
        {offeredPrompt ? (
          <div className={`${className} composer-suggested-prompt`}>
            <span aria-hidden="true">{offeredPrompt}</span>{" "}
            <button aria-label="Use suggestion" className="composer-accept-prompt" onClick={acceptPrompt} onMouseDown={(event) => event.preventDefault()} tabIndex={-1} title="Use suggestion" type="button">Tab</button>
          </div>
        ) : null}
        <div aria-hidden="true" className="composer-image-tag-layer">
          {imageTagPositions.map((position) => {
            const image = overlayTags(images, clips).find((candidate) => candidate.id === position.id);
            if (!image) return null;
            const kind = image.tag.match(/^\[(terminal|file|chat)-/)?.[1];
            return (
              <span className={kind ? `composer-image-tag composer-${kind}-tag` : "composer-image-tag"} key={`${image.id}:${position.top}:${position.left}`} style={{ left: position.left, top: position.top, width: position.width }}>
                {position.text}
              </span>
            );
          })}
        </div>
      </div>
      {suggestions.length ? (
        <div id={pickerID} aria-label={contextRef.current?.kind === "command" ? "Command suggestions" : "File suggestions"} className="at-mention-picker" role="listbox" style={pickerPosition ? { left: pickerPosition.left, bottom: pickerPosition.top } satisfies CSSProperties : undefined}>
          {suggestions.map((suggestion, index) => (
            <button
              aria-selected={index === selected}
              id={`${pickerID}-${index}`}
              tabIndex={-1}
              className={`at-mention-picker-item${index === selected ? " is-selected" : ""}`}
              key={suggestion.path}
              onMouseDown={(event) => { event.preventDefault(); selectSuggestion(suggestion); }}
              role="option"
              type="button"
            >
              <span>{suggestion.description ? suggestion.tag : `@${suggestion.path.split("/").at(-1)}`}</span><small>{suggestion.description ?? (suggestion.isDirectory ? `${suggestion.path}/` : suggestion.path)}</small>
            </button>
          ))}
        </div>
      ) : null}
      {selectedImage ? createPortal(
        <ImageLightbox key={selectedImage.id}
          color={selectedToolColor} eraserTool={selectedEraserTool}
          image={selectedImage} images={previewImages} isColorPaletteOpen={isColorPaletteOpen}
          onClose={() => setSelectedImageID(null)} onImagesChange={onImagesChange}
          onRefresh={refreshImageSource} onSelectIndex={moveSelectedImage}
          selectedIndex={selectedImageIndex} selectionTool={selectedSelectionTool}
          sketchTool={selectedSketchTool} textSize={textSize} tool={selectedTool}
        >
          <Toolbar {...lightboxTools} imageCount={previewImages.length} selectedImageIndex={selectedImageIndex} />
        </ImageLightbox>,
        document.body,
      ) : null}
    </div>
    {onImagesChange ? <>
      {attachmentPickerOpen ? createPortal(<NewProjectDialog isOpen folderOnly title="Attach files" onConfirmLocalFolder={() => {}} onClose={() => setAttachmentPickerOpen(false)} onConfirmFiles={async paths => {
        const composer = latestComposerRef.current;
        const files = await readNativeAttachments(paths);
        if (composer.value !== latestComposerRef.current.value || composer.images !== latestComposerRef.current.images) throw new Error("The message changed. Select the files again.");
        latestComposerRef.current.attach(files);
      }} />, document.body) : null}
      <button aria-label="Attach files" title="Attach files" className="composer-image-upload" onClick={() => setAttachmentPickerOpen(true)} type="button">
        <svg aria-hidden="true" viewBox="0 0 24 24"><path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48" /></svg>
      </button>
    </> : null}
    </>
  );
}


function RemoveImageIcon() {
  return <svg aria-hidden="true" viewBox="0 0 16 16"><path d="m4 4 8 8M12 4l-8 8" /></svg>;
}
