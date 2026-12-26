import { orderSubagentTools, subagentLabel } from "./subagents/hierarchy";
import { memo, useEffect, useRef, useState, type CSSProperties, type RefObject } from "react";
import { createPortal } from "react-dom";
import type { ChatImage, ChatMessage, RateLimitResumeTarget } from "./chatTypes";
import { formatErrorResetLabel, parseChatBannerError, rateLimitResetAtMs } from "./chatMessageUtils";
import { ComposerCrownIcon } from "./ChatComposer";
import type { ActiveSubagent } from "./chatViewTypes";
import { CloseIcon } from "./ChatIcons";
import { keepImagePreviewOpen } from "./imagePreview";
import { MarkdownContent } from "./MarkdownContent";

export function CheckpointLabel({ className, label }: { className?: string; label: string }) {
  return (
    <span aria-label={`Checkpoint ${label}`} className={`chat-checkpoint-label${className ? ` ${className}` : ""}`} title={`Checkpoint ${label}`}>
      {label}
    </span>
  );
}

export function InterruptedGenerationMarker() {
  return (
    <div aria-label="Generation stopped" className="chat-interrupted" role="status">
      <span aria-hidden="true" className="chat-interrupted-line is-left" />
      <span className="chat-interrupted-label">generation stopped</span>
      <span aria-hidden="true" className="chat-interrupted-line is-right" />
    </div>
  );
}

export function ChatAttachments({ images }: { images: ChatImage[] }) {
  return images.some(image => image.kind !== "file") ? <ChatImageAttachments images={images} includeVideos /> : null;
}

export function ChatImageAttachments({ fit = false, images: attachments, includeVideos = false }: { fit?: boolean; images: ChatImage[]; includeVideos?: boolean }) {
  const images = attachments.filter(image => image.kind !== "file" && (includeVideos || image.kind !== "video"));
  const [selectedImageIndex, setSelectedImageIndex] = useState<number | null>(null);
  const selectedImage = selectedImageIndex === null ? undefined : images[selectedImageIndex];
  const stripRef = useRef<HTMLDivElement>(null);
  const capacity = useStripCapacity(stripRef, fit);
  const shownCount = images.length > capacity ? capacity - 1 : images.length;
  const hiddenCount = images.length - shownCount;

  useEffect(() => {
    if (selectedImageIndex === null) return;
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        setSelectedImageIndex(null);
        return;
      }
      if (images.length > 1 && (event.key === "ArrowLeft" || event.key === "ArrowRight")) {
        event.preventDefault();
        event.stopPropagation();
        setSelectedImageIndex((current) => {
          if (current === null) return current;
          const offset = event.key === "ArrowLeft" ? -1 : 1;
          return (current + offset + images.length) % images.length;
        });
        return;
      }
      if (event.target instanceof HTMLVideoElement) return;
      event.preventDefault();
      event.stopPropagation();
    };
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    document.addEventListener("keydown", closeOnEscape, true);
    return () => {
      document.body.style.overflow = previousOverflow;
      document.removeEventListener("keydown", closeOnEscape, true);
    };
  }, [images.length, selectedImageIndex]);

  useEffect(() => {
    if (selectedImageIndex !== null && selectedImageIndex >= images.length) setSelectedImageIndex(null);
  }, [images.length, selectedImageIndex]);

  function moveSelectedImage(offset: number) {
    setSelectedImageIndex((current) => current === null ? current : (current + offset + images.length) % images.length);
  }

  return (
    <>
      <div aria-label="Attached images" className={`composer-image-previews chat-message-images${fit ? " is-fit" : ""}`} ref={stripRef}>
        {images.slice(0, shownCount).map((image, index) => (
          <figure
            className={`composer-image-preview${image.kind === "video" ? " is-video" : ""}`}
            key={`${image.name}-${index}`}
            onClick={() => setSelectedImageIndex(index)}
            onKeyDown={(event) => {
              if (event.key === "Enter" || event.key === " ") {
                event.preventDefault();
                setSelectedImageIndex(index);
              }
            }}
            role="button"
            tabIndex={0}
          >
            {image.kind === "video" ? <video aria-label={`Open preview of ${image.name}`} muted playsInline preload="metadata" src={image.url} tabIndex={-1} /> : <img alt={`Open preview of ${image.name}`} src={image.url} />}
          </figure>
        ))}
        {hiddenCount > 0 ? (
          <button aria-label={`Show ${hiddenCount} more images`} className="composer-image-preview chat-image-more" onClick={() => setSelectedImageIndex(shownCount)} type="button">
            +{hiddenCount}
          </button>
        ) : null}
      </div>
      {selectedImage ? createPortal(
        <div
          aria-label={`Image preview: ${selectedImage.name}`}
          aria-modal="true"
          className="composer-image-lightbox chat-message-lightbox"
          onClick={() => setSelectedImageIndex(null)}
          onMouseDown={(event) => event.stopPropagation()}
          role="dialog"
        >
          <button aria-label="Close preview" className="chat-image-lightbox-close" onClick={() => setSelectedImageIndex(null)} type="button"><CloseIcon /></button>
          {images.length > 1 ? (
            <button aria-label="Previous image" className="composer-image-lightbox-nav is-previous" onClick={(event) => { event.stopPropagation(); moveSelectedImage(-1); }} type="button">
              <ChatImageArrowIcon direction="left" />
            </button>
          ) : null}
          <div className="composer-image-lightbox-stage">
            {selectedImage.kind === "video"
              ? <video aria-label={selectedImage.name} autoPlay className="composer-image-lightbox-image" controls key={selectedImage.url} onClick={(event) => event.stopPropagation()} playsInline src={selectedImage.url} />
              : <img onClick={keepImagePreviewOpen} alt={selectedImage.name} className="composer-image-lightbox-image" src={selectedImage.url} />}
          </div>
          {images.length > 1 ? (
            <button aria-label="Next image" className="composer-image-lightbox-nav is-next" onClick={(event) => { event.stopPropagation(); moveSelectedImage(1); }} type="button">
              <ChatImageArrowIcon direction="right" />
            </button>
          ) : null}
          {images.length > 1 ? <div className="composer-image-lightbox-count chat-image-lightbox-count">{selectedImageIndex! + 1} / {images.length}</div> : null}
        </div>,
        document.body,
      ) : null}
    </>
  );
}

function useStripCapacity(ref: RefObject<HTMLDivElement | null>, enabled: boolean): number {
  const [capacity, setCapacity] = useState(Number.POSITIVE_INFINITY);
  useEffect(() => {
    const node = ref.current;
    if (!enabled || !node || typeof ResizeObserver === "undefined") return;
    const measure = () => {
      const style = getComputedStyle(node);
      const gap = parseFloat(style.columnGap) || 0;
      const tile = (node.firstElementChild as HTMLElement | null)?.offsetWidth || 96;
      const width = node.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
      setCapacity(Math.max(1, Math.floor((width + gap) / (tile + gap))));
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, [enabled, ref]);
  return capacity;
}

export function ChatImageArrowIcon({ direction }: { direction: "left" | "right" }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d={direction === "left" ? "m14 6-6 6 6 6" : "m10 6 6 6-6 6"} />
    </svg>
  );
}

function openSectionOnce(node: HTMLDetailsElement | null) {
  if (!node || node.dataset.initialOpen) return;
  node.open = true;
  node.dataset.initialOpen = "";
}

export const CompactionCard = memo(function CompactionCard({ message }: { message: ChatMessage }) {
  const retainedMessages = message.retainedMessages ?? [];

  return (
    <section aria-label="Context compaction" className="chat-compaction" data-message-kind="compaction">
      <details className="chat-compaction-card">
        <summary className="chat-compaction-summary">
          <span className="chat-compaction-title">Context compacted</span>
          <svg aria-hidden="true" className="chat-compaction-chevron" viewBox="0 0 24 24">
            <path d="m7 10 5 5 5-5" />
          </svg>
        </summary>
        <div className="chat-compaction-body">
          <details className="chat-compaction-section" ref={openSectionOnce}>
            <summary className="chat-compaction-section-summary">
              <span className="chat-compaction-eyebrow">Summary</span>
              <svg aria-hidden="true" className="chat-compaction-section-chevron" viewBox="0 0 24 24">
                <path d="m7 10 5 5 5-5" />
              </svg>
            </summary>
            <div className="chat-compaction-section-body">
              <div className="chat-compaction-markdown">
                <MarkdownContent content={message.summary ?? ""} />
              </div>
            </div>
          </details>
          <details className="chat-compaction-section" ref={openSectionOnce}>
            <summary className="chat-compaction-section-summary">
              <span className="chat-compaction-eyebrow">Recent messages</span>
              <svg aria-hidden="true" className="chat-compaction-section-chevron" viewBox="0 0 24 24">
                <path d="m7 10 5 5 5-5" />
              </svg>
            </summary>
            <div className="chat-compaction-section-body">
              <div className="chat-retained-messages">
                {retainedMessages.map((retainedMessage, index) => (
                  <div className={`chat-retained-message is-${retainedMessage.role}`} key={`${retainedMessage.role}-${index}`}>
                    <div className="chat-retained-content">
                      {retainedMessage.images?.length ? <ChatAttachments images={retainedMessage.images} /> : null}
                      <MarkdownContent content={retainedMessage.content} preserveLineBreaks={retainedMessage.role === "user"} />
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </details>
        </div>
      </details>
    </section>
  );
}, (previous, next) => previous.message.id === next.message.id && previous.message.summary === next.message.summary && retainedSignature(previous.message) === retainedSignature(next.message));

function retainedSignature(message: ChatMessage) {
  return (message.retainedMessages ?? []).map((retained) => `${retained.role}\n${retained.content}`).join("\n");
}

export function ModeSwitchNotice({ onCancel, progress }: { onCancel: () => void; progress: number }) {
  const percentage = Math.round(Math.max(0, Math.min(1, progress)) * 100);

  return (
    <section aria-label="Switching to Agent mode" className="chat-mode-switch" aria-live="polite">
      <div className="chat-mode-switch-header">
        <div className="chat-mode-switch-copy">
          <span aria-hidden="true" className="chat-mode-switch-icon"><ComposerCrownIcon /></span>
          <span>Switching to Agent mode</span>
        </div>
        <button className="chat-mode-switch-cancel" onClick={onCancel} type="button">Stay in Chat</button>
      </div>
      <div aria-label={`${percentage}% complete`} aria-valuemax={100} aria-valuemin={0} aria-valuenow={percentage} className="chat-mode-switch-progress" role="progressbar">
        <span style={{ transform: `scaleX(${progress})` }} />
      </div>
  </section>
  );
}

export function SubagentActivityIndicator({ isExpanded, onOpenSubagent, onToggle, subagents }: { isExpanded: boolean; onOpenSubagent: (messageID: string, toolID: string) => void; onToggle: () => void; subagents: ActiveSubagent[] }) {
  const count = subagents.length;

  return (
    <section aria-label={`${count} subagents working`} className={`chat-subagent-indicator${isExpanded ? " is-expanded" : ""}`}>
      <button aria-expanded={isExpanded} className="chat-subagent-indicator-toggle" onClick={onToggle} type="button">
        <i aria-hidden="true" className="chat-subagent-indicator-dot" />
        <span className="chat-subagent-indicator-label">
          <span className="chat-subagent-indicator-count">{count}</span>
          <span>subagents working</span>
        </span>
        <svg aria-hidden="true" className="chat-subagent-indicator-chevron" viewBox="0 0 24 24">
          <path d="m7 10 5 5 5-5" />
        </svg>
      </button>
      {isExpanded ? (
        <div className="chat-subagent-indicator-list">
          {orderSubagentTools(subagents.map(entry => entry.tool)).map(tool => {
            const messageID = subagents.find(entry => entry.tool.id === tool.id)!.messageID;
            return (
            <button
              aria-label={`Open ${subagentLabel(tool)} chat: ${tool.input ?? "Untitled subagent"}`}
              data-subagent-depth={tool.subagentDepth ?? 1}
              className="chat-subagent-indicator-item"
              style={{ "--subagent-indent": `${Math.max(0, (tool.subagentDepth ?? 1) - 1) * 16}px` } as CSSProperties}
              key={tool.id}
              onClick={() => onOpenSubagent(messageID, tool.id)}
              type="button"
            >
              <i aria-hidden="true" className="chat-subagent-indicator-item-dot" />
              <span className="chat-subagent-indicator-level">{subagentLabel(tool)}</span>
              <span>{tool.input ?? "Untitled subagent"}</span>
            </button>
          ); })}
        </div>
      ) : null}
    </section>
  );
}

export function RateLimitResumeCard({ isResuming, onToggle, raw, resetAt, scheduledAt, target }: {
  isResuming: boolean;
  onToggle: (armed: boolean) => void;
  raw: string;
  resetAt?: number;
  scheduledAt?: number;
  target?: RateLimitResumeTarget;
}) {
  const [now, setNow] = useState(() => Date.now());
  const armed = scheduledAt !== undefined;
  const resetAtMs = scheduledAt ?? resetAt ?? rateLimitResetAtMs(raw);
  const waitingForReset = resetAtMs !== undefined && resetAtMs > now;

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);

  const banner = parseChatBannerError(raw);
  const statusText = (resetAtMs === undefined ? undefined : formatErrorResetLabel(resetAtMs / 1000, 0, now)) ?? banner.resetLabel ?? banner.title;
  const models = Array.from(new Set([
    target?.model,
    ...(target?.subagents ?? []).map((sub) => sub.model),
  ].filter((value): value is string => Boolean(value))));
  const modelsLabel = [banner.source ?? target?.provider, models.join(", ")].filter(Boolean).join(" · ");

  const buttonLabel = isResuming ? "Resuming..." : armed ? "Cancel auto-resume" : waitingForReset ? "Resume at reset" : "Resume now";

  return (
    <div aria-label="Resume after rate limit" className="chat-rate-limit-resume-card" role="region">
      <div className="chat-rate-limit-resume-info">
        <span className="chat-rate-limit-resume-text">{statusText}</span>
        {modelsLabel ? <span className="chat-rate-limit-resume-models" title={modelsLabel}>{modelsLabel}</span> : null}
      </div>
      <button className={`chat-rate-limit-resume-button${armed ? " is-armed" : ""}`} disabled={isResuming} onClick={() => onToggle(!armed)} type="button">
        {buttonLabel}
      </button>
    </div>
  );
}
