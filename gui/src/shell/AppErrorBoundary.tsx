import { Component, type ReactNode } from "react";
import { reloadPage } from "../platform";
import { markReload } from "../reloadDiagnostics";
import "./appErrorBoundary.css";

type State = { failed: boolean };

export class AppErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  render(): ReactNode {
    if (!this.state.failed) return this.props.children;
    return (
      <section className="app-error-recovery" role="alert">
        <p>Solomon stopped responding.</p>
        <div>
          <button type="button" onClick={() => this.setState({ failed: false })}>Try again</button>
          <button type="button" onClick={() => { markReload("error-boundary"); reloadPage(); }}>Reload Solomon</button>
        </div>
      </section>
    );
  }
}
