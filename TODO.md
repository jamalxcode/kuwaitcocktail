# To do

Open work, most useful first within each group. Finished work is in the [changelog](CHANGELOG.md), and the reasoning is in the [design discussion](docs/DESIGN.md).

## Next

- [ ] Measure real models on longer tasks than the four of *Test my AIs*. Automated tests use a scripted stand-in.
- [ ] See that YouTube and other real sites stay signed in after quitting and across an update. The automatic test uses a page of its own.
- [ ] Fill in a real sign-in from Apple Passwords and from 1Password by hand.
- [ ] Switch between desktops with a video playing and see that it is there at once. The automatic test covers the window instead.
- [ ] Find a way to have AliExpress and Shein open in the chosen language. Both go by the country and ignore language cookies.
- [ ] Watch whether the offers in the address bar come at the right moment on real sites: other languages, subscriptions, blocked copying.
- [ ] See on real sites how many sign-ins now last, and how many icons are found without asking.
- [ ] Try translation, sponsor skipping and refusing cookies on real sites by hand.
- [ ] Try one real model of each specialized kind. Automated tests use a stand-in.
- [ ] Try the microphone, a real download and importing from real browsers by hand. Automated tests leave those alone.
- [ ] Save and record from real video sites by hand, and check that a recording has sound in the installed app.
- [ ] Download a real torrent by hand, such as a Linux image. Automated tests share one between two programs on the same Mac.
- [ ] Watch for false alarms from the lists of dangerous sites and the checks for mistyped addresses.
- [ ] Save captioned, encrypted-but-free (AES-128) and HEVC streams.
- [ ] Try a real AI in Ollama and in LM Studio.
- [ ] Try remote terminals against a real second Mac and a Windows PC.
- [ ] Check by hand with a real mouse: dragging tabs and bars, resizing the sidebar, full screen.
- [ ] Confirm that long tasks continue while the screen is locked.
- [ ] Watch whether the news order feels right after some weeks of real use.
- [ ] Try today’s appointments with a real calendar. The automatic test cannot answer the question macOS asks.

## Later

- [ ] Sign and notarize the app, so macOS opens it without a warning. Needs a paid Apple Developer account.
- [ ] Tor browsing: a Tor window whose tabs reach sites only through the Tor network, `.onion` addresses included. WebKit can send a tab's traffic through a SOCKS proxy from macOS 14 (`WKWebsiteDataStore.proxyConfigurations`). To settle first: shipping Tor with the app or using one already installed; nothing may go around it (name lookups, WebRTC, downloads, torrents, the AI); a page must fail rather than load without Tor; and the window must say plainly that WebKit does not hide a computer as well as Tor Browser does.

## Windows

- [ ] Implement `platform.Host` on WebView2.
- [ ] Implement `platform.Secrets` with the TPM.
- [ ] Installer, using `assets/Kuwait-Cocktail.ico`.

## Project

- [ ] Choose a licence for the code. Until then the default applies: others may read it but not reuse it. The tracker, ad and banner lists keep their own licence, CC BY-SA 3.0, and the MP3 encoder (shine-mp3) keeps the LGPL.
- [ ] Refresh the tracker, ad and banner lists before each release with `make blocklist`.

## Not planned

- Telemetry, crash reports, online search suggestions or fetching site icons: each would send something out without being asked.
- Browser extensions: they can read every page.
