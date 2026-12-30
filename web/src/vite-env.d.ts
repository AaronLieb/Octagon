/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** The Go API's address, as the browser reaches it. Read at build time. */
  readonly REACT_APP_API_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
