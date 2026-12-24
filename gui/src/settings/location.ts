const locationEvent = "solomon-settings-location";
const licenseParameter = "license";

function normalizedPathname(pathname = window.location.pathname) {
  return pathname.replace(/\/+$/, "") || "/";
}

export function isSettingsPath(pathname = window.location.pathname) {
  return normalizedPathname(pathname) === "/settings";
}

export function subscribeSettingsLocation(onChange: () => void) {
  window.addEventListener("popstate", onChange);
  window.addEventListener(locationEvent, onChange);
  return () => {
    window.removeEventListener("popstate", onChange);
    window.removeEventListener(locationEvent, onChange);
  };
}

function publishLocation() {
  window.dispatchEvent(new Event(locationEvent));
}

export function showSettings() {
  if (!isSettingsPath()) window.history.pushState(null, "", "/settings");
  publishLocation();
}

export function hideSettings() {
  if (!isSettingsPath()) return;
  window.history.pushState(null, "", "/");
  publishLocation();
}

export function showLicenses(name: string) {
  window.history.pushState(null, "", `/settings?${new URLSearchParams({ [licenseParameter]: name })}`);
  publishLocation();
}

export function requestedLicense(search = window.location.search) {
  return new URLSearchParams(search).get(licenseParameter);
}

export function forgetRequestedLicense() {
  if (requestedLicense() !== null) window.history.replaceState(null, "", "/settings");
}
