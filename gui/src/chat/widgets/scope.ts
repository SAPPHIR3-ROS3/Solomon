import { createContext } from "react";

export type WidgetScope = { projectID: string; chatID: string };

export const WidgetScopeContext = createContext<WidgetScope | null>(null);
