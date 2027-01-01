# Publishing MyPC on the Microsoft Store

A Store install has no SmartScreen warning: Microsoft signs and installs the
package. Individual developer accounts are free.

## 1. Create the app (about 10 minutes)

1. Sign up at <https://storedeveloper.microsoft.com> as an **Individual** developer.
2. In [Partner Center](https://partner.microsoft.com/dashboard/apps-and-games/overview), choose **Apps and games → New product → MSIX or PWA app** and reserve the name **MyPC**. If it's taken, try *MyPC Remote* and update `DisplayName` in `packaging/msix/AppxManifest.xml`.
3. Open **Product management → Product identity** and copy three values into GitHub (**Settings → Secrets and variables → Actions → Variables**):

   | GitHub variable | Partner Center field |
   |---|---|
   | `MSIX_IDENTITY_NAME` | Package/Identity/Name |
   | `MSIX_PUBLISHER` | Package/Identity/Publisher (starts with `CN=`) |
   | `MSIX_PUBLISHER_DISPLAY_NAME` | Package/Properties/PublisherDisplayName |

4. **Actions → Store package → Run workflow**. Download the **MyPC-msix** artifact from the run and unzip it to get `MyPC.msix`.

## 2. Submission (about 20 minutes, then a few days of review)

**Pricing and availability:** Free, all markets.

**Properties:** Category *Utilities & tools*. Privacy policy URL: `https://my-pc-brown.vercel.app/privacy`.
Tick "This product accesses, collects or transmits personal information" (Google sign-in and device name).

**Age ratings:** complete the questionnaire. No user-generated content is shared between users.

**Packages:** upload `MyPC.msix`.

**Restricted capability `runFullTrust`:** when asked why, paste:

> MyPC is a desktop companion app that lets the signed-in owner control their own PC (shut down, restart, sleep, lock, volume, media keys, presentation keys) from their phone. It needs full trust to call Win32 power, input and audio APIs and to run at sign-in via the declared startup task. It doesn't install drivers or services, run arbitrary code, or act on any PC except one its owner has paired with their own account.

**Store listing (English):**

- **Description:**

  > Control your PC from your phone, from anywhere.
  >
  > MyPC connects your Windows PC to your Google account. Open the MyPC website on your phone, over Wi-Fi or mobile data, to shut down, restart, sleep or lock your PC, change the volume, skip music tracks, drive a slideshow, open apps and links, send text to the PC's clipboard or take a screenshot.
  >
  > No port forwarding, no VPN, no router setup. MyPC keeps one secure outbound connection and only accepts commands from your own account. Every command is signed and checked on the PC.
  >
  > How it works:
  > 1. Install MyPC on your PC.
  > 2. On your phone, open my-pc-brown.vercel.app, sign in with Google and tap Add a PC.
  > 3. Type the 8-character code into MyPC. Done.

- **What's new in this version:** First Store release.
- **Product features:** Shut down, restart, sleep and lock remotely · Volume and media controls · Presentation remote · Send text to the clipboard · Screenshots · Works over mobile data
- **Screenshots:** at least one 1366×768 or larger PNG. Take one of the setup window and one of the phone dashboard.
- **Logos:** a 1:1 box art of 1080×1080 or 2160×2160. `web/public/icon-512.png` upscaled works, or export `web/src/app/icon.svg` at 2160 px.
- **Copyright:** © 2027 Aarit Poddar
- **Support contact / website:** `https://my-pc-brown.vercel.app`

**Submission options → Notes for certification:**

> To test: install, then open https://my-pc-brown.vercel.app on any browser, sign in with a Google account, tap "Add a PC" and enter the 8-character code in the MyPC window. The PC then appears online and responds to commands such as Lock or Volume. Nothing on the PC changes until the tester presses a button on the website.

## 3. After approval

1. Copy the Store ID (12 characters, starts with `9`) from **Product identity**.
2. In Vercel, set `NEXT_PUBLIC_MS_STORE_ID` to it and redeploy. Pairing then shows **Get it from Microsoft Store**.
3. For updates, rerun the **Store package** workflow and upload the new `MyPC.msix` as a new submission.

## How the Store build differs

- Windows installs it and starts it at sign-in through the declared startup task. Users can turn that off in *Settings → Apps → Startup*.
- The agent detects the package and skips its own installer, Run key and Installed apps entry. Uninstalling from the Start menu removes everything.
- Pairing needs the code typed once, because a Store install has no file name to carry it.
