const directory = import.meta.url;

// The development server serves the files directly, without one module each.
export const logoURL = (name: string) => new URL(`../../assets/providers/${name}.svg`, directory).href;
