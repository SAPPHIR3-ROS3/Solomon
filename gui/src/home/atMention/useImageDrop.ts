import { CHAT_REFERENCE, readChatAttachment } from "../../chat/references";
import { useEffect, type RefObject } from "react";
import type { ComposerImageAttachment } from "../../chat/composerTypes";
import { attachmentFiles, attachmentPaths, readNativeAttachments, supportsNativeAttachments } from "../attachments";
import { NATIVE_IMAGE_DROP_EVENT, usesNativeFileDrops } from "../imageDrops";
import { notifyError } from "../../notifications/store";

type DropOptions = {
  canAttachImages: boolean;
  shellRef: RefObject<HTMLDivElement | null>;
  latestComposerRef: RefObject<{ attach: (files: File[]) => void; value: string; images: ComposerImageAttachment[] }>;
  pasteRequestRef: RefObject<number>;
  setIsDraggingImages: (dragging: boolean) => void;
};

export function useImageDrop({ canAttachImages, shellRef, latestComposerRef, pasteRequestRef, setIsDraggingImages }: DropOptions) {
  useEffect(() => {
    if (!canAttachImages) return;
    const target: HTMLElement | null = shellRef.current?.closest<HTMLFormElement>("form") ?? shellRef.current;
    if (!target) return;
    let depth = 0;
    let active = true;
    const visible = () => target.isConnected && target.getClientRects().length > 0 &&
      getComputedStyle(target).visibility === "visible" && !target.closest('[aria-hidden="true"], [inert]');
    const insideComposer = (event: DragEvent) => {
      const bounds = target.getBoundingClientRect();
      return event.clientX >= bounds.left && event.clientX < bounds.right &&
        event.clientY >= bounds.top && event.clientY < bounds.bottom;
    };
    const imageDrag = (event: DragEvent, data: DataTransfer) => {
      if (data.types.includes(CHAT_REFERENCE)) return insideComposer(event);
      return Array.from(data.types ?? []).includes("Files") || Array.from(data.items ?? []).some(item => item.kind === "file") ||
        (supportsNativeAttachments() && Array.from(data.types ?? []).includes("text/uri-list"));
    };
    const reset = () => { depth = 0; setIsDraggingImages(false); };
    const attachPaths = (paths: string[]) => {
      if (!paths.length || !visible()) return;
      const composer = latestComposerRef.current;
      void readNativeAttachments(paths).then((images) => {
        if (active && visible() && composer.value === latestComposerRef.current.value &&
            composer.images === latestComposerRef.current.images) latestComposerRef.current.attach(images);
      }).catch((error: unknown) => {
        if (active) notifyError(`Unable to attach dropped files: ${String(error)}`);
      });
    };
    const nativeDrop = (event: Event) => {
      reset();
      if (!visible()) return;
      pasteRequestRef.current += 1;
      attachPaths((event as CustomEvent<string[]>).detail);
    };
    const enter = (event: DragEvent) => {
      if (!visible() || !event.dataTransfer || !imageDrag(event, event.dataTransfer)) return;
      event.preventDefault();
      event.stopPropagation();
      depth += 1;
      setIsDraggingImages(true);
    };
    const over = (event: DragEvent) => {
      if (!visible() || !event.dataTransfer || !imageDrag(event, event.dataTransfer)) return;
      event.preventDefault();
      event.stopPropagation();
      event.dataTransfer.dropEffect = "copy";
    };
    const leave = () => {
      depth = Math.max(0, depth - 1);
      if (!depth) setIsDraggingImages(false);
    };
    const drop = (event: DragEvent) => {
      reset();
      if (!visible()) return;
      const data = event.dataTransfer;
      if (!data) return;
      if (data.types.includes(CHAT_REFERENCE)) {
        if (!insideComposer(event)) return;
        event.preventDefault();
        event.stopImmediatePropagation();
        pasteRequestRef.current += 1;
        const composer = latestComposerRef.current;
        void readChatAttachment(data.getData(CHAT_REFERENCE)).then((file) => {
          if (!active || !visible()) return;
          const current = latestComposerRef.current;
          if (current.value !== composer.value || current.images !== composer.images) {
            notifyError("The message changed. Drop the chat again.");
            return;
          }
          current.attach([file]);
        }).catch((error: unknown) => {
          if (active) notifyError(error instanceof Error ? error.message : "Unable to attach chat");
        });
        return;
      }
      const paths = supportsNativeAttachments() ? attachmentPaths(data) : [];
      const hasFiles = Array.from(data.types ?? []).includes("Files") ||
        Array.from(data.items ?? []).some((item) => item.kind === "file") || data.files.length > 0;
      if (!hasFiles && !paths.length) return;
      event.preventDefault();
      if (usesNativeFileDrops() && supportsNativeAttachments()) return;
      event.stopPropagation();
      pasteRequestRef.current += 1;
      const files = attachmentFiles(data);
      if (files.length) latestComposerRef.current.attach(files);
      else if (paths.length) attachPaths(paths);
    };
    window.addEventListener("dragenter", enter, true);
    window.addEventListener("dragover", over, true);
    window.addEventListener("dragleave", leave, true);
    window.addEventListener("dragend", reset, true);
    window.addEventListener("drop", drop, true);
    window.addEventListener(NATIVE_IMAGE_DROP_EVENT, nativeDrop);
    return () => {
      active = false;
      window.removeEventListener("dragenter", enter, true);
      window.removeEventListener("dragover", over, true);
      window.removeEventListener("dragleave", leave, true);
      window.removeEventListener("dragend", reset, true);
      window.removeEventListener("drop", drop, true);
      window.removeEventListener(NATIVE_IMAGE_DROP_EVENT, nativeDrop);
    };
  }, [canAttachImages]);
}
