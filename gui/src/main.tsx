import { installDiagnostics, reportGUIError } from "./diagnostics";
import { reportPageLoad } from "./reloadDiagnostics";
import { watchPulseAnimations } from "./animationSync";
import { installTextHistory } from "./textHistory";
import "./pageStyles";
import { Fragment, StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { preloadPages } from "./shell/pages";
import { Surfaces } from "./shell/surfaces";
import { AppErrorBoundary } from "./shell/AppErrorBoundary";
import { fetchIdentities } from "./projects/identities";

installDiagnostics();
reportPageLoad();
void fetchIdentities("").catch((error: unknown) => reportGUIError(error, "startup-identities"));
import "./styles.css";
import "./pulse.css";
import "./theme/themes.css";
import "./typography.css";
import "./editor/editor.css";
import "./responsive.css";
import "./emoji.css";

// Keep Tab available to editors and completion menus without moving focus.
document.addEventListener("keydown", (event) => {
  if (event.key === "Tab") {
    event.preventDefault();
  }
}, true);

preloadPages();
installTextHistory();
watchPulseAnimations();

declare const __SOLOMON_STRICT_MODE__: boolean;
const Checks = typeof __SOLOMON_STRICT_MODE__ === "undefined" || __SOLOMON_STRICT_MODE__ ? StrictMode : Fragment;

createRoot(document.getElementById("root")!, {
 onUncaughtError: (error) => reportGUIError(error, "react-uncaught"),
 onCaughtError: (error) => reportGUIError(error, "react-caught"),
 onRecoverableError: (error) => reportGUIError(error, "react-recoverable"),
}).render(
  <Checks>
    <AppErrorBoundary>
      <App />
      <Surfaces />
    </AppErrorBoundary>
  </Checks>,
);
