import { useSyncExternalStore } from "react";
import { subscribeSettingsLocation } from "../settings/location";

function openID() {
  return new URLSearchParams(window.location.search).get("open") ?? "";
}

export function useOpenID() {
  return useSyncExternalStore(subscribeSettingsLocation, openID);
}

export function openMemory(id: string) {
  if (id === openID()) return;
  window.history.pushState(null, "", id ? `/memory?${new URLSearchParams({ open: id })}` : "/memory");
  window.dispatchEvent(new Event("solomon-settings-location"));
}
