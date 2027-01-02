# Move MyPC to a Supabase project in Mumbai

Supabase can't change an existing project's region, so this creates a new
project in **South Asia (Mumbai)** and points the website at it. About 10
minutes. The old Ireland project keeps working until you switch Vercel.

## 1. Create the project (about 3 min)

1. <https://supabase.com/dashboard> → **New project**.
2. Name: `MyPC`. Region: **South Asia (Mumbai)**. Set a database password (save it). **Create**.

## 2. Create the database (about 1 min)

1. **SQL Editor → New query**.
2. Open <https://github.com/spruceworld/MyPC/blob/main/supabase/setup.sql>, click **Copy raw file**, paste it in, then click **Run**.
   You should see "Success. No rows returned".

## 3. Google sign-in (about 3 min)

1. **Authentication → Sign In / Providers → Google**: turn it on, paste the same **Client ID** and **Client Secret** you used before, then **Save**. Copy the **Callback URL** shown there.
2. [Google Cloud Console → Credentials](https://console.cloud.google.com/apis/credentials) → your OAuth client → **Authorized redirect URIs** → **Add URI** → paste the callback URL → **Save**.
3. Back in Supabase, **Authentication → URL Configuration**:
   - Site URL: `https://my-pc-brown.vercel.app`
   - Redirect URLs: add `https://my-pc-brown.vercel.app/**`

## 4. Point the website at Mumbai (about 2 min)

1. Supabase **Project Settings → API Keys**: copy the **Project URL** (`https://xxxx.supabase.co`, nothing after it), the **publishable** key and the **secret** key.
2. Vercel → MyPC → **Settings → Environment Variables**, set for Production:

   | Name | Value |
   |---|---|
   | `NEXT_PUBLIC_SUPABASE_URL` | the new Project URL |
   | `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` | the new publishable key |
   | `SUPABASE_SECRET_KEY` | the new secret key |
   | `NEXT_PUBLIC_CONTACT_EMAIL` | the email shown in the Privacy policy and Terms |

3. **Deployments → ⋯ → Redeploy**.

## 5. Re-pair the PC (about 1 min)

1. Open the site on your phone and sign in (a new, empty account on the new server).
2. On the PC, install **MyPC 2.3** (Download on the Add a PC screen) and type the code.
   The agent asks the website which server to use, so no new build is needed.

## 6. Tidy up

Once everything works, pause or delete the old Ireland project in Supabase.
