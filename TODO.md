# To do

Open work, most useful first within each group. Finished work is in the [changelog](CHANGELOG.md), and the reasoning is in the [design discussion](docs/DESIGN.md).

## Next

- [ ] Measure real models on everyday tasks: quality, speed and cost. Automated tests use a scripted stand-in.
- [ ] Try one real model of each specialized kind. Automated tests use a stand-in.
- [ ] Let the assistant make pictures itself when asked in the chat.
- [ ] Record from the microphone for transcription.
- [ ] Try remote terminals against a real second Mac and a Windows PC.
- [ ] Check by hand with a real mouse: dragging tabs and bars, resizing the sidebar, full screen.
- [ ] Confirm that long tasks continue while the screen is locked.
- [ ] Download list with progress and cancel.
- [ ] Encrypted bookmark export and import, for moving to another Mac.

## Later

- [ ] Sign and notarize the app, so macOS opens it without a warning. Needs a paid Apple Developer account.
- [ ] Keep local storage too for sites where the user stays signed in.
- [ ] Rearrange bookmarks and group them in folders.
- [ ] Choose which tools appear in the tools bar.
- [ ] Optional saved chats, encrypted.
- [ ] More than one window.

## Windows

- [ ] Implement `platform.Host` on WebView2.
- [ ] Implement `platform.Secrets` with the TPM.
- [ ] Installer, using `assets/Kuwait-Cocktail.ico`.

## Project

- [ ] Choose a licence for the code. Until then the default applies: others may read it but not reuse it. The tracker list keeps its own licence, CC BY-SA 3.0.
- [ ] Refresh the tracker list before each release with `make blocklist`.

## Not planned

- Telemetry, crash reports, online search suggestions or fetching site icons: each would send something out without being asked.
- Browser extensions: they can read every page.
