import { createContext } from "react";

export type WidgetScope = { projectID: string; chatID: string; reply?: (text: string, previous: string) => void };

export const WidgetScopeContext = createContext<WidgetScope | null>(null);
