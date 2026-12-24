const PULSE_ANIMATION = "chat-activity-pulse";

export function watchPulseAnimations(): () => void {
  document.addEventListener("animationstart", alignPulse);
  return () => document.removeEventListener("animationstart", alignPulse);
}

function alignPulse(event: AnimationEvent): void {
  if (event.animationName !== PULSE_ANIMATION || !(event.target instanceof Element)) return;
  for (const animation of event.target.getAnimations({ subtree: true })) {
    if (animation instanceof CSSAnimation && animation.animationName === PULSE_ANIMATION) animation.startTime = 0;
  }
}
