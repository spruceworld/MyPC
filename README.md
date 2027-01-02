# MyPC
https://my-pc-brown.vercel.app
Control your Windows PC from your phone, from anywhere. Sign in with Google, pair a PC with an 8‑character code, then shut it down, restart, sleep, lock, change the volume, skip tracks, run a slideshow, open apps and links, copy text to the PC's clipboard, send a message to the screen or take a screenshot, all over mobile data. You don't need port forwarding or a VPN. Install it on your phone's home screen with one tap (**Install app**).

```
 Phone (any browser / PWA)             Supabase                          Windows PC
┌────────────────────────┐   insert   ┌──────────────────────────┐  nudge ┌───────────────────────┐
│ Next.js on Vercel      │──────────▶ │ commands (RLS)           │──────▶ │ MyPC.exe (Go, 8 MB)   │
│ Google sign-in         │            │ trigger → signed nudge   │  (ws)  │ outbound only         │
│ live dashboard         │◀────────── │ devices / commands       │◀────── │ runs it at once       │
└────────────────────────┘  realtime  └──────────────────────────┘  RPC   │ agent_complete() RPC  │
                                                                           └───────────────────────┘
```

## How it works

- **Web** (`web/`): Next.js 16 on Vercel. Google OAuth through Supabase Auth. The dashboard is a client view that listens to Supabase Realtime `postgres_changes`, so device status and command results update live. It installs as a PWA on Android.
- **Database** (`supabase/migrations/`): four tables (`devices`, `device_tokens`, `pairing_codes`, `commands`), row level security, and `SECURITY DEFINER` RPCs for the agent. Inserting a command fires `realtime.send()` to the device's topic with the command itself, HMAC-signed.
- **Agent** (`agent/`): one Go binary. Installed by `MyPC-Setup.exe` (one administrator prompt), it runs as a **Windows service** from power-on, before anyone signs in. The service's SYSTEM worker holds the connection and the device token (in `%ProgramData%\MyPC`, readable only by SYSTEM and administrators) and runs shutdown, restart and sleep itself. A **session helper**, started at each sign-in, carries out desktop commands (keys, volume, clipboard, screenshots, apps). The service sends these over an access-controlled named pipe and only accepts helpers that are its own binary. A supervisor restarts the worker within seconds if it crashes, hangs or is killed, and Windows restarts the service itself. At pairing, the agent asks the website which Supabase project to use, so moving regions needs no new build.

### Security model

- People only ever read or write their own rows (RLS). The browser can insert only `device_id`, `type` and `params` into `commands`, and can't set a status or a result.
- The agent isn't a Supabase user. It holds a 256‑bit device token, which the database stores only as a SHA‑256 hash. The hashes sit in a table that no client policy can read.
- **Nudges are signed.** Each command in a nudge carries an HMAC-SHA256 over `id|type|params|timestamp`, keyed with the device's token hash. Only the agent, which hashes its own token, and the database know that key. The agent ignores nudges that fail verification or are more than 90 seconds old, and fetches over authenticated RPC instead. It remembers command ids, so nothing runs twice. Someone who learns a device's random topic name can read command contents, but can't forge or replay them.
- The agent re-validates every command: a fixed list of types, bounded parameters, apps by **id from an allowlist** (never a path), keystrokes from a fixed list (no free typing), and http/https links only. Someone who takes over an account still can't run arbitrary programs.
- Queued commands expire after 15 minutes. A "shut down" sent while the PC slept won't fire hours later.
- Pairing codes are single use, expire in 15 minutes and carry about 40 bits of randomness.
- Removing a device in the dashboard revokes its token. The agent notices within 30 seconds and uninstalls itself.

### What "wake" can and can't do

| PC state | Works? |
|---|---|
| On or locked | Yes, in about a second |
| Asleep, with **Wake from sleep** on | Within 10 minutes: a hidden scheduled task wakes the PC and the agent runs what is queued |
| Shut down or unplugged | No, because no software is running |
| Unlock with your password | No. Windows doesn't let programs type credentials at the lock screen, on purpose |

## Set up your own instance

### 1. Supabase

1. Create a project. Apply the migration: `supabase link && supabase db push`, or paste `supabase/migrations/*.sql` into the SQL editor.
2. **Auth → Providers → Google**: enable it with a Google Cloud OAuth client (Web application). Add `https://<project>.supabase.co/auth/v1/callback` as an authorized redirect URI in Google Cloud.
3. **Auth → URL configuration**: set Site URL to your Vercel URL and add `https://<your-domain>/auth/callback` to the redirect URLs (and `http://localhost:3000/auth/callback` for development).
4. **Realtime → Settings**: keep public channels allowed. The agent joins a public topic, which is safe because nudges carry no data.
5. Note the URL, the publishable key (`sb_publishable_…`) and the secret key (`sb_secret_…`).

### 2. Vercel

Import the repo with **Root Directory = `web`** and set:

| Variable | Value |
|---|---|
| `NEXT_PUBLIC_SUPABASE_URL` | `https://<project>.supabase.co` |
| `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` | `sb_publishable_…` |
| `SUPABASE_SECRET_KEY` | `sb_secret_…` (server only, for screenshot uploads) |
| `NEXT_PUBLIC_AGENT_DOWNLOAD_URL` | optional. Defaults to the latest GitHub Release (`MyPC-Setup.exe`) |

### 3. Agent build (GitHub Actions)

In **Settings → Secrets and variables → Actions**, add the variables `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY` and `SITE_URL` (your Vercel URL), and the secret `SUPABASE_SECRET_KEY`. Then run **Release agent** (Actions tab). It bakes the public settings into `mypc-agent.exe` and uploads it to `storage/downloads`, which is what the dashboard's download button serves.

### 4. Use it

Sign in, tap **Add a PC**, run `mypc-agent.exe` on the PC and type the code.

### Windows SmartScreen

Windows warns about any downloaded program that isn't code-signed and hasn't built up reputation. The embedded publisher name, icon and version info make the exe look like a normal product, but only a signature removes the warning:

| Option | Cost | Effect |
|---|---|---|
| [Azure Trusted Signing](https://learn.microsoft.com/azure/trusted-signing/) | about $10/month | Signed by your verified identity. The cheapest route, and reputation builds quickly. |
| OV code-signing certificate | about $100–400/year | Signed. The warning fades as downloads build reputation. |
| [Submit the file to Microsoft](https://www.microsoft.com/wdsi/filesubmission) | free | Clears false positives in Defender. Doesn't sign anything. |

The free route is the **Microsoft Store**: see [docs/microsoft-store.md](docs/microsoft-store.md). The `Store package` workflow builds and install-tests `MyPC.msix`.

Until it's signed, choose *More info → Run anyway* once. After that the agent starts on its own at sign-in.

**Extra apps**: create `%LOCALAPPDATA%\MyPC\apps.json`:

```json
[{ "id": "spotify", "name": "Spotify", "path": "%APPDATA%\\Spotify\\Spotify.exe" }]
```

**Uninstall**: remove the PC in the dashboard, or run `%LOCALAPPDATA%\MyPC\MyPC.exe --uninstall`.

## Development

```bash
# web
cd web && cp .env.example .env.local && npm install && npm run dev
```

```bash
# agent: core logic runs on any OS; Windows actions are stubbed elsewhere
cd agent && go test ./...
```

```bash
# agent against your project from Linux/macOS, in the foreground
cd agent && MYPC_SUPABASE_URL=https://<project>.supabase.co MYPC_SUPABASE_KEY=sb_publishable_... go run . --foreground
```

```bash
# database smoke test on a plain Postgres 16
PGHOST=localhost PGUSER=postgres supabase/tests/run_local.sh
```

Layout:

```
agent/                  Go agent (main loop, realtime client, Windows platform, installer)
web/                    Next.js app (login, dashboard, /api/agent/screenshot)
supabase/migrations/    schema, RLS, RPCs, storage buckets
supabase/tests/         smoke test with Supabase stubs
.github/workflows/      CI and agent release
```
