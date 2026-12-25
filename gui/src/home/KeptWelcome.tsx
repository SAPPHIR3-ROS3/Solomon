import { useRef, type ComponentProps, type ReactElement } from "react";
import { Welcome } from "./Welcome";

type WelcomeProps = ComponentProps<typeof Welcome>;

// The hidden home screen keeps its last element, so it renders once when it is
// hidden and not again until it is shown.
export function KeptWelcome(props: WelcomeProps) {
  const last = useRef<ReactElement<WelcomeProps> | null>(null);
  if (props.isVisible || !last.current || last.current.props.isVisible) last.current = <Welcome {...props} />;
  return last.current;
}
