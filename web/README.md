# Octagon web

The React + TypeScript site for Octagon, built with [Vite](https://vite.dev) and
tested with [Vitest](https://vitest.dev). It talks to the Go API in `api/`.

Needs Node 22 or 24 (`.nvmrc`). Run `npm ci` after pulling changes to
`package-lock.json`.

| Command              | Does                                                       |
| -------------------- | ---------------------------------------------------------- |
| `npm start`          | Dev server on `PORT` (default 3000), reloading on changes  |
| `npm run build`      | Type-checks, then builds the site into `build/`            |
| `npm run preview`    | Serves `build/` locally                                    |
| `npm test`           | Runs every test once                                       |
| `npm run test:watch` | Reruns tests as files change                               |
| `npm run typecheck`  | `tsc --noEmit`                                             |
| `npm run lint`       | ESLint, failing on any warning                             |
| `npm run check`      | Type-check, lint and test: run before committing           |

`REACT_APP_API_URL` sets the API's address at build time (default
`http://localhost:8080`). Production builds with
`REACT_APP_API_URL=https://octagon.beer npm run build`. Only variables starting
with `REACT_APP_` reach the browser, through `import.meta.env`.
