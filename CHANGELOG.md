# Changelog

## 0.2.0 – 2027-01-01

- New bookmark menu: Keep forever, Save for later, Visit once, Forget completely.
- Websites visited twice are bookmarked automatically and removed after 90 unused days. Can be turned off per site or entirely.
- Reminders bring a page back tomorrow, next week or on a date.
- Find similar websites with the AI.
- Home page shows bookmarks, most visited first, and pages saved for later.
- Bookmarks are encrypted with the Secure Enclave. Existing favorites move over and are removed from the unencrypted settings file.

## 0.1.2 – 2027-01-01

Security and privacy fixes. Everyone should update.

- Fixed: crafted links in AI replies could run code in the browser's interface and turn off approvals. Replies are now built without HTML parsing, and the interface refuses injected scripts.
- Fixed: button labels and dialog text from a site you had refused to share could reach the AI.
- Fixed: the check on data-carrying addresses could be avoided by first opening the destination. It now also covers many short addresses and typed text.
- Fixed: some consequential buttons and links were not recognised. Buttons the browser cannot identify now ask.
- Consent is now per AI company, and frames from other sites need their own. The router no longer receives text written by the working model.
- If tracker blocking cannot start, pages no longer open unprotected.
- The API key can be used while the screen is locked. Existing key files upgrade themselves.
- Fixed: AI replies did not appear while the window was covered, and slow pages could be read before they had content.

## 0.1.1 – 2027-01-01

The OpenRouter key is now stored with CryptoKit AES-256-GCM, locked to the Secure Enclave, instead of in the keychain. It is decrypted only for each request. A key saved by 0.1.0 must be added again.

## 0.1.0 – 2027-01-01

First version: WebKit browser for macOS, AI sidebar with full browser control, OpenRouter model choice and automatic routing, approvals, privacy ledger, in-memory cookies with automatic removal, tracker blocking.
