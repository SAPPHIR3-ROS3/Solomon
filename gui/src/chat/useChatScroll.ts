import { useCallback, useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject, type WheelEvent } from "react";

const FOLLOW_BOTTOM_THRESHOLD_PX = 48;
const USER_SCROLL_INTENT_TIMEOUT_MS = 250;
const SCROLL_POSITION_EPSILON_PX = 0.01;
const SCROLL_DURATION_MS = 320;
const SCROLL_TARGET_MARGIN_PX = 24;

type ChatScrollPosition = { top: number; following: boolean };
const positions = new Map<string, ChatScrollPosition>();
const positionKey = (chatID: string) => `solomon.chat-scroll.v1.${chatID}`;
function readPosition(chatID: string): ChatScrollPosition | undefined {
  if (positions.has(chatID)) return positions.get(chatID);
  try {
    const value = JSON.parse(window.sessionStorage.getItem(positionKey(chatID)) ?? "null");
    if (value && Number.isFinite(value.top) && value.top >= 0 && typeof value.following === "boolean") return value;
  } catch { /* Scroll restoration remains available in memory. */ }
}
export function followsLatestMessage(chatID: string): boolean {
  return readPosition(chatID)?.following ?? true;
}
function writePosition(chatID: string, position: ChatScrollPosition) {
  positions.set(chatID, position);
  try { window.sessionStorage.setItem(positionKey(chatID), JSON.stringify(position)); } catch { /* Retain the position in memory. */ }
}

// Chats share the same composer, so a new one starts from the last measurements
// and restyles its transcript only when they really differ.
let measuredDock: { height: number; surfaceTop: string } | undefined;

type NullableRef<T> = RefObject<T | null>;

type UseChatScrollOptions = {
  bottomInset?: number;
  chatID: string;
  composerDockRef?: NullableRef<HTMLElement>;
  composerRef?: NullableRef<HTMLElement>;
  contentKey: string;
  detachedRef?: RefObject<boolean>;
  viewRef?: NullableRef<HTMLElement>;
};

type ChatScrollBindings = {
  isAwayFromBottom: boolean;
  messagesRef: NullableRef<HTMLDivElement>;
  messagesShellRef: NullableRef<HTMLDivElement>;
  onMessagesKeyDown: (event: KeyboardEvent<HTMLDivElement>) => void;
  onMessagesPointerDown: () => void;
  onMessagesScroll: () => void;
  onMessagesWheel: (event: WheelEvent<HTMLElement>) => void;
  scrollToBottom: () => void;
  scrollToElement: (element: HTMLElement, side?: -1 | 0 | 1) => void;
  viewStyle: Record<string, string>;
};

export function useChatScroll({ bottomInset, chatID, composerDockRef, composerRef, contentKey, detachedRef, viewRef }: UseChatScrollOptions): ChatScrollBindings {
  const messagesShellRef = useRef<HTMLDivElement | null>(null);
  const messagesRef = useRef<HTMLDivElement | null>(null);
  const [isAwayFromBottom, setIsAwayFromBottom] = useState(false);
  const [dockHeight, setDockHeight] = useState<number | null>(composerDockRef && measuredDock ? measuredDock.height : null);
  const [viewStyle] = useState<Record<string, string>>(() => ({
    ...(composerDockRef && measuredDock ? { "--chat-composer-dock-height": measuredDock.height + "px", "--chat-composer-surface-top": measuredDock.surfaceTop } : {}),
    "--chat-scroll-shadow-opacity": "1",
  }));
  const isFollowingBottomRef = useRef(true);
  const lastScrollTopRef = useRef(0);
  const scrollFrameRef = useRef<number | null>(null);
  const isAnimatingScrollRef = useRef(false);
  const userScrollIntentRef = useRef(false);
  const restoringRef = useRef(false);
  const userScrollIntentTimerRef = useRef<number | null>(null);

  const showScrollShadow = useCallback((shell: HTMLElement) => {
    const { style } = viewRef?.current ?? shell;
    const opacity = String(Math.min(1, shell.scrollTop / 18));
    if (style.getPropertyValue("--chat-scroll-shadow-opacity") !== opacity) style.setProperty("--chat-scroll-shadow-opacity", opacity);
  }, [viewRef]);

  const cancelScheduledScroll = useCallback(() => {
    isAnimatingScrollRef.current = false;
    if (scrollFrameRef.current === null) return;
    window.cancelAnimationFrame(scrollFrameRef.current);
    scrollFrameRef.current = null;
  }, []);

  const scheduleScrollToBottom = useCallback(() => {
    if (!isFollowingBottomRef.current || userScrollIntentRef.current || isAnimatingScrollRef.current) return;
    const shell = messagesShellRef.current;
    if (!shell) return;
    const top = Math.max(0, shell.scrollHeight - shell.clientHeight);
    if (Math.abs(shell.scrollTop - top) <= SCROLL_POSITION_EPSILON_PX) {
      lastScrollTopRef.current = shell.scrollTop;
      return;
    }
    shell.scrollTop = top;
    lastScrollTopRef.current = shell.scrollTop;
  }, []);

  const markUserScrollIntent = useCallback(() => {
    if (isAnimatingScrollRef.current) isFollowingBottomRef.current = false;
    userScrollIntentRef.current = true;
    cancelScheduledScroll();
    if (userScrollIntentTimerRef.current !== null) window.clearTimeout(userScrollIntentTimerRef.current);
    userScrollIntentTimerRef.current = window.setTimeout(() => {
      userScrollIntentRef.current = false;
      userScrollIntentTimerRef.current = null;
      scheduleScrollToBottom();
    }, USER_SCROLL_INTENT_TIMEOUT_MS);
  }, [cancelScheduledScroll, scheduleScrollToBottom]);

  const onMessagesScroll = useCallback(() => {
    const shell = messagesShellRef.current;
    if (!shell) return;

    if (restoringRef.current) return;
    const currentScrollTop = shell.scrollTop;
    const movedUp = currentScrollTop < lastScrollTopRef.current - SCROLL_POSITION_EPSILON_PX;
    const distanceFromBottom = shell.scrollHeight - currentScrollTop - shell.clientHeight;
    const detached = detachedRef?.current ?? false;
    setIsAwayFromBottom(detached || distanceFromBottom > FOLLOW_BOTTOM_THRESHOLD_PX);
    if (movedUp && userScrollIntentRef.current) {
      isFollowingBottomRef.current = false;
      userScrollIntentRef.current = false;
      if (userScrollIntentTimerRef.current !== null) {
        window.clearTimeout(userScrollIntentTimerRef.current);
        userScrollIntentTimerRef.current = null;
      }
      cancelScheduledScroll();
    } else if (!detached && distanceFromBottom <= FOLLOW_BOTTOM_THRESHOLD_PX) {
      isFollowingBottomRef.current = true;
    }
    lastScrollTopRef.current = currentScrollTop;
    writePosition(chatID, { top: currentScrollTop, following: isFollowingBottomRef.current });
    showScrollShadow(shell);
  }, [cancelScheduledScroll, chatID, detachedRef, showScrollShadow]);

  const animateScroll = useCallback((following: boolean, positionAt: (shell: HTMLDivElement, progress: number) => number) => {
    cancelScheduledScroll();
    isFollowingBottomRef.current = following;
    userScrollIntentRef.current = false;
    if (userScrollIntentTimerRef.current !== null) {
      window.clearTimeout(userScrollIntentTimerRef.current);
      userScrollIntentTimerRef.current = null;
    }
    const shell = messagesShellRef.current;
    if (!shell) return;
    const startedAt = performance.now();
    const duration = window.matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : SCROLL_DURATION_MS;
    isAnimatingScrollRef.current = true;
    const animate = (now: number) => {
      const progress = duration === 0 ? 1 : Math.min(1, (now - startedAt) / duration);
      shell.scrollTop = positionAt(shell, 1 - Math.pow(1 - progress, 3));
      isFollowingBottomRef.current = following;
      lastScrollTopRef.current = shell.scrollTop;
      if (progress < 1) {
        scrollFrameRef.current = window.requestAnimationFrame(animate);
      } else {
        scrollFrameRef.current = null;
        isAnimatingScrollRef.current = false;
        if (following) setIsAwayFromBottom(false);
      }
    };
    scrollFrameRef.current = window.requestAnimationFrame(animate);
  }, [cancelScheduledScroll]);

  const scrollToBottom = useCallback(() => {
    const startTop = messagesShellRef.current?.scrollTop ?? 0;
    animateScroll(true, (shell, progress) => startTop + (Math.max(0, shell.scrollHeight - shell.clientHeight) - startTop) * progress);
  }, [animateScroll]);

  const scrollToElement = useCallback((element: HTMLElement, side: -1 | 0 | 1 = 0) => {
    const targetTop = (shell: HTMLDivElement) => {
      const top = shell.scrollTop + element.getBoundingClientRect().top - shell.getBoundingClientRect().top - SCROLL_TARGET_MARGIN_PX;
      return Math.min(Math.max(0, top), Math.max(0, shell.scrollHeight - shell.clientHeight));
    };
    const shell = messagesShellRef.current;
    if (!shell) return;
    const distance = side === 0 ? shell.scrollTop - targetTop(shell) : -side * shell.clientHeight / 2;
    if (side !== 0) shell.scrollTop = targetTop(shell) + distance;
    animateScroll(false, (current, progress) => element.isConnected ? targetTop(current) + distance * (1 - progress) : current.scrollTop);
  }, [animateScroll]);

  const onMessagesPointerDown = useCallback(() => {
    markUserScrollIntent();
  }, [markUserScrollIntent]);

  const onMessagesWheel = useCallback((event: WheelEvent<HTMLElement>) => {
    if (event.deltaY !== 0) markUserScrollIntent();
  }, [markUserScrollIntent]);

  const onMessagesKeyDown = useCallback((event: KeyboardEvent<HTMLDivElement>) => {
    if ([" ", "ArrowDown", "ArrowUp", "End", "Home", "PageDown", "PageUp"].includes(event.key)) {
      markUserScrollIntent();
    }
  }, [markUserScrollIntent]);

  useLayoutEffect(() => {
    cancelScheduledScroll();
    const saved = readPosition(chatID);
    isFollowingBottomRef.current = saved?.following ?? true;
    restoringRef.current = Boolean(saved && !saved.following);
    userScrollIntentRef.current = false;
    if (userScrollIntentTimerRef.current !== null) {
      window.clearTimeout(userScrollIntentTimerRef.current);
      userScrollIntentTimerRef.current = null;
    }
    const shell = messagesShellRef.current;
    const restore = () => {
      if (shell && saved && !saved.following) {
        shell.scrollTop = saved.top;
        lastScrollTopRef.current = shell.scrollTop;
      }
      restoringRef.current = false;
      setIsAwayFromBottom(Boolean(shell && !isFollowingBottomRef.current && (detachedRef?.current || shell.scrollHeight - shell.scrollTop - shell.clientHeight > FOLLOW_BOTTOM_THRESHOLD_PX)));
      scheduleScrollToBottom();
      if (shell) showScrollShadow(shell);
    };
    restore();
    return () => {
      writePosition(chatID, { top: restoringRef.current && saved ? saved.top : lastScrollTopRef.current, following: isFollowingBottomRef.current });
      cancelScheduledScroll();
    };
  }, [cancelScheduledScroll, chatID, detachedRef, scheduleScrollToBottom, showScrollShadow]);

  useLayoutEffect(() => {
    const view = viewRef?.current;
    const dock = composerDockRef?.current;
    const composer = composerRef?.current;
    if (view && dock && composer && dockHeight !== null) {
      const next = dockHeight + "px";
      if (view.style.getPropertyValue("--chat-composer-dock-height") !== next) view.style.setProperty("--chat-composer-dock-height", next);
      const surfaceTop = Math.max(0, Math.round(composer.getBoundingClientRect().top - dock.getBoundingClientRect().top)) + "px";
      if (view.style.getPropertyValue("--chat-composer-surface-top") !== surfaceTop) view.style.setProperty("--chat-composer-surface-top", surfaceTop);
      measuredDock = { height: dockHeight, surfaceTop };
    }
    scheduleScrollToBottom();
  }, [contentKey, dockHeight, scheduleScrollToBottom, viewRef, composerDockRef, composerRef]);

  useLayoutEffect(() => {
    const messages = messagesRef.current;
    const shell = messagesShellRef.current;
    if (!messages || !shell || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(scheduleScrollToBottom);
    observer.observe(messages, { box: "border-box" });
    observer.observe(shell);
    return () => observer.disconnect();
  }, [scheduleScrollToBottom]);

  useLayoutEffect(() => {
    const dock = composerDockRef?.current;
    const view = viewRef?.current;
    if (!dock || !view) return;
    const read = () => {
      const height = Math.round(dock.getBoundingClientRect().height);
      setDockHeight((current) => current !== null && Math.abs(current - height) < 2 ? current : height);
    };
    read();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(read);
    observer.observe(dock);
    return () => observer.disconnect();
  }, [bottomInset, composerDockRef, viewRef]);

  useLayoutEffect(() => () => {
    cancelScheduledScroll();
    if (userScrollIntentTimerRef.current !== null) window.clearTimeout(userScrollIntentTimerRef.current);
  }, [cancelScheduledScroll]);

  return { isAwayFromBottom, messagesRef, messagesShellRef, onMessagesKeyDown, onMessagesPointerDown, onMessagesScroll, onMessagesWheel, scrollToBottom, scrollToElement, viewStyle };
}
