# Nightshift app

Tauri 2 + React + TypeScript desktop UI for nightshiftd (see `../SPEC.md`).

- `npm run tauri dev` runs the app against the daemon on `127.0.0.1:47777`.
- `VITE_MOCK=1 npm run dev` serves the UI in a browser with in-memory mock data (no daemon needed).
- `npm run tauri build` builds `Nightshift.app`.

The HTTP client and contract types live in `src/lib/api.ts`.
