# Design discussion

How Kuwait Cocktail works, why it was built this way, and what each choice costs. The README covers how to use it.

## Goals, in order

1. **Nothing leaves the Mac without the user knowing.** This wins over convenience whenever the two conflict.
2. **The AI can really operate the browser**, not just talk about the page.
3. **The user picks the models**, or lets a router pick.
4. **A Windows version later**, without rewriting the core.

## Overview

```
 UI (one HTML file)          web pages (WKWebView, one per tab)
        │ commands                 │ page.js in an isolated world
        ▼                          ▼
 internal/browser ◄──── internal/platform (Objective-C, Swift)
   tabs, cookie jars, bookmarks, consent facts
        ▲
        │ agent.Browser interface
 internal/agent ── OpenRouter
   model loop, tools, router, approvals, spending
```

Go holds all the logic. The native layer is kept thin and sits behind two interfaces, `platform.Host` and `platform.Secrets`.

## Decisions

### WebKit, with Go around it
WebKit ships with macOS, is what Safari uses, and adds nothing to the download. Embedding Chromium would add well over 100 MB and need constant security updates. **Cost:** features Apple keeps for approved browsers, such as passkeys, are missing. Windows has no supported WebKit, so a port needs WebView2.

### The interface is a web page behind the tabs
The toolbar, sidebar and settings are one HTML file in its own web view. Pages are native views laid over its page area. Menus that must appear above a page work by cutting a hole in the page view. The interface refuses injected scripts, and AI replies are built as plain DOM nodes, never parsed as HTML, because a hostile page can steer what the model writes.

### Everything looks like an object
Icons are rendered from small 3D scenes in `assets/icons/render.swift`, so the whole set shares one light and can be changed in one place. What you press is raised, what you write or read in is sunk, and the assistant floats. The sunk edge over a web page is a native layer above it that lets clicks through, because pages cover the interface.

### The AI reads a text outline, not pixels
`page.js` turns a page into text with numbered controls, and the model acts on the numbers. This is cheaper, faster and more exact than screenshots, and it lets passwords be replaced before anything is read. Screenshots remain for canvas apps, charts and layout. The script runs in an isolated world that pages cannot see or change. **Cost:** controls drawn on a canvas are invisible to it.

### Consent follows content, and is checked last
Every message in the chat is tagged with the sites it came from. The final step before a request drops anything the user has not agreed to share with that AI company. Checking once, at the exit, is safer than trusting every tool to check.

- Consent is per site and per AI company.
- Frames from other sites need their own consent, and are covered in screenshots until then.
- Pages the AI looks up in signed-out tabs need no answer, because they show what anyone could see; a setting brings the question back. They used to need one per task, which left people looking at a search page and a question instead of an answer. They are tagged apart, so this never covers the same site in a tab where the user is signed in.

### Lookups happen out of sight
Questions are answered in the chat. Searches run in hidden tabs with their own empty cookie jars, never in the user's, and close when the task ends. **Cost:** the search engine and the pages see requests the user did not watch; the chat shows each step as it happens.

### Personal details are swapped for labels
Emails, phone and ID numbers are replaced at the same exit where consent is checked, and put back only in the chat on screen or in a field the AI fills. Giving one to a different site asks first. Patterns with check digits are used where they exist, to avoid hiding prices and dates. **Limit:** names, addresses and text in pictures are not caught.

### The terminal is the system's own
Terminal tabs run the user's shell, and remote ones the system's `ssh`, so keys and known computers stay where they are. Commands ask unless they match a short list of ones that only look, even in full control, since a terminal has no undo. A list of dangerous commands would always miss some.

### The page decides the risk, not the model
Approval depends on the real control: its role, its words, its form. The model's own description is ignored, since a page could talk it into calling "Pay" harmless. Unknown buttons ask. **Limit:** a dishonest site can still label a harmful button "Next".

### Carrying data between sites is limited
A hostile page can ask the AI to put private text into an address on another site. Once a chat holds content from one site, longer text going to another site the user did not name needs approval, and small amounts add up against a cap. **Limit:** very small amounts still fit under it.

### The address bar shows only what has loaded
WebKit reports the next address while the old page is still on screen, which let a page pose as another site (fixed in 0.3.0). The native layer now changes origin only when a new document is shown. Addresses the user types still appear at once.

### Cookies live in memory, in separate jars
Sites opened in separate tabs get separate in-memory stores. Data goes a few minutes after the last tab leaves the site, since sign-ins often pass through another site and back. **Cost:** people are signed out a lot, so staying signed in can be chosen per site. Only cookies are kept, not local storage.

### Secrets are sealed by the Secure Enclave
The API key, bookmarks, kept sign-ins and saved tabs are each encrypted with AES-256-GCM, under a key derived with a private key that never leaves the chip. There is no keychain, password or Touch ID, and no plaintext fallback. **Cost:** files cannot be moved to another Mac, and malware already running as the user could ask the enclave too. The README describes that limit.

### Trackers are blocked by a built-in list
The list is compiled into the app, so this protection works from the first page and without a download. It uses whole hosts and simple paths from EasyList and EasyPrivacy, and the lists' own exceptions. WebKit compiles it once, in about two seconds, and keeps the result. **Cost:** it is only as new as the build.

### Ads and banners are WebKit's work
EasyList's filters are turned into WebKit's own rules, so blocking happens outside the page, costs nothing in scripts and tells pages nothing. Filters that would need a script in the page are left out. One invalid selector would void its whole group, so those are dropped when the list is made. Hiding a cookie banner is not consent, but some pages wait for an answer, so the browser presses *Reject* on the makers it knows by exact name; guessing from button text could press *Accept*.

### The disguise is WebKit's, not ours
Scripts that fake canvas or audio can be noticed by the page and miss workers, which makes a browser easier to recognize. WebKit has the noise Safari uses in private windows, and the browser turns it on for each page. **Cost:** the switch is not in WebKit's public headers. The browser asks whether it exists before using it, so a later macOS without it loses the feature, and the tests would show that. Floating video uses a switch of the same kind.

### Dangerous sites come from downloaded lists
Threat lists go stale within days, so a built-in one would be theatre. The browser downloads HaGeZi's lists once a day and matches on this Mac. The alternative, asking a service about each address, would tell someone where the user goes. **Cost:** GitHub sees once a day that this IP address fetched a list, and it is in the ledger. The lists carry no signatures. We accept HTTPS plus checks on the contents: a minimum size, no sudden collapse, plain names only, and a built-in set of well-known sites that no list can block.

One place decides about every page, redirects included: WebKit asks before each navigation and waits for the browser's answer. Parts of pages are blocked by WebKit's own rules instead, which cost nothing at run time. Lookalike and mistype checks compare with about 400 well-known sites and the user's bookmarks. Mistypes are only questioned in addresses the user typed, and never when the word is an everyday one, because false alarms teach people to press *Open anyway*.

### Video is saved, never unlocked
Files and HLS are fetched with the page's own cookies. Transport streams are rewritten as MP4 in Go, and AVFoundation joins tracks and extracts sound, so there is no ffmpeg to ship. Players that are fed in parts are saved by watching what the page hands to its player, only in a tab where the user asked, after a reload; other pages cannot see that this exists. Encryption and DRM are refused rather than worked around. Recording uses ScreenCaptureKit on the browser's own window. It needs a macOS permission, and is the only way that works for everything else.

### Torrents use a library
The protocol has many parts that only fail in the wild, so this is one of the few places with a dependency: rain, which is small, MIT-licensed and written in Go. Its remote control is off and other people’s computers cannot connect to it, only the other way round; the cost is somewhat fewer people to download from. One UDP port is open while a torrent runs, for the shared directory that finds people. Sharing ends with the download. A page can send people to a magnet link, so each one waits for a click in the browser's own interface.

### One question about money
The task pauses at a limit the user sets. Old pages are dropped from the chat in groups rather than one at a time, because providers only discount text that is the same from the start.

### One queue for every download
WebKit downloads files itself; videos, sounds and torrents are fetched by the browser. All of them stand in one queue, kept in Go, which decides whose turn it is. WebKit's own are held at the moment they ask where to go, so a waiting one has already reached the site. **Cost:** a site may hang up on one that waits very long; *Try again* then asks anew. Videos saved as they play go one at a time and cannot pause, because their page has to run.

### Updates are signed with our own key
Once a day the browser reads the changelog in this repository and lights up a button. Pressing it downloads the release, checks an Ed25519 signature over the version and the file, and swaps the app when the user agrees to restart; if anything fails, the old app stays. The public key is built in and the private key stays on the developer's Mac, so control of the repository alone is not enough to send out a false update. The daily check is the only request the browser makes by itself, and it can be turned off. **Cost:** losing the private key ends automatic updates for existing copies.

### Forms for specialized models come from the catalogue
OpenRouter lists which fields, sizes, voices and lengths each image, video or speech model takes. The form is built from that list, and the filled form is checked against it again before anything is sent, so new models work without a new version. Requests are never repeated automatically, because making something twice costs twice. Most of these models cannot promise zero retention, so the permission is asked for each request instead of in Settings. **Cost:** a limit OpenRouter does not list shows up only as an error from the model.

### A page goes through the form, not around it
Turning a page into a picture, a recording or a song fills in the form instead of sending the page straight to the model. So the user sees exactly what will leave the Mac, and the same checks on price and retention apply. A summary is a separate request to a chat model, without tools and with its own consent, which names the site and counts once: if another tab is in front by then, it asks again. Personal details become words such as “an email address”, because a placeholder cannot be swapped back inside a picture or a voice.

macOS cannot write MP3, and some speech models only give plain sound, so a small encoder in Go is built in. It is only good with one channel, which is all a voice needs; songs are kept as the model made them.

### Estimates admit what they do not know
The cost of a form is worked out from published prices only. If a price depends on something not chosen yet, a range is shown; if it is not published, the form says so rather than guess. The monthly limit uses OpenRouter's own figure for the key plus what was spent since, and when that cannot be checked nothing is sent. **Cost:** some models show no figure.

### AIs on this Mac use the same path
They speak the same language as OpenRouter, so they use the same code with another address, no key, and no consent question because nothing leaves the Mac. Only loopback addresses are accepted, so a mistyped one cannot send pages to another computer. The ledger still lists each request.

### Kept chats hold words, not pages
A saved chat has what was said and nothing the assistant read. Consent is not saved either.

### Backups have a password, unlike everything else
Other files are locked to this Mac's Secure Enclave, which a move to another Mac must get around. The backup key comes from the password through PBKDF2 with a million rounds. **Cost:** a weak password can be guessed by anyone who gets the file, so ten characters is the minimum, and secrets such as the API key are left out.

### Each window has its own interface
Windows share tabs, bookmarks, settings and one assistant in Go; each shows its own subset of the tabs. Moving a tab moves its live page. **Cost:** terminals live in the interface of their window and cannot move.

### The start page sorts at home
A personal page usually means an account that knows its user. Here the publishers' public feeds are fetched the same way whatever the user reads, and ranking happens on the Mac: words from page titles that came up more than once, sites used, freshness, and some variety. Asking a news search for the user's interests would have given better matches and told a stranger what they are. Counts fade instead of being dated lists, so the file says what matters now and not what was visited when. The directory is part of the app for the same reason.

News follows The World Now, whose lesson is that the number of different outlets on a story says more about its weight than any one headline. Reports are joined when their headlines share several telling words. **Cost:** some reports of one event stay apart, and now and then two events meet; the other headlines are one press away.

Widgets have a column, a width of one to three columns and, if the user chose one, a height; the page stacks them itself, so they cannot overlap and a narrower window needs no second arrangement. A layout is only this list of places. Contents are kept apart, which is why changing the layout loses nothing. **Cost:** a widget cannot float with a gap above it.

Widgets use the same surfaces as the rest of the window, kept as variables at the top of the style sheet: keys stand out, fields are pressed in, panels float. An own look for one page, however pretty, made the browser feel like two programs.

Weather and prices need a stranger, so they wait for a press and say who is asked. News pictures are chosen by how many outlets carry a story, never by what the user reads, so a publisher learns nothing from being asked. Surprises come from a list in the app for the same reason.

The start page and My website are two buttons because one button that did either depended on a setting nobody remembers.

### A source has to be shown, not claimed
A link to a page proves little if the page does not say it. Answers therefore carry a few words from the page, which the browser looks up in what the AI read before showing them as a source. **Cost:** slightly longer answers, and a right claim with a misquoted source is marked too.

### Conveniences that tell someone something are off
Skipping sponsors and loading links ahead are off until turned on, and the archive is asked only on a press. Loading ahead stays within one site and leaves out links that look like they do something. Rendering every link in the background was considered and left out: it would visit pages the user never chose, run their scripts and use a lot of memory.

### Offers come from the page, tips come once
A browser with many features needs a way to show the right one. Three rules keep that calm. An offer appears only when the page gives a reason: another language, a subscription notice, a blocked copy. The page is looked at on the Mac, by letters, common words and the labels sites publish for search engines, so no service learns what is open. An offer never acts by itself, because each of these sends something. And a tip is shown once, when its feature first helps, at least a minute and a half after the last.

### A request for a picture is recognized by rules
Asking a model which AI fits would send the words before the user sees a cost. A few patterns in English and Arabic decide on the Mac. They miss some requests, which then go to the chat model, and it can still offer to make the picture. A wrong match costs one click on *Ask the chat instead*.

### Undo claims only what it can do
Each reversible step keeps how to take it back: what a field held, the page before, the tab that was open. Before undoing, the browser checks that the page and the field are still as the assistant left them, and otherwise says why not. Buttons pressed on a site are never offered, because a site rarely has a way back.

### Site icons come from the page in front
Browsers usually fetch an icon file for every site. Here the page that is open anyway is searched for an icon written into it or for its logo, which is drawn to a small picture on the Mac. This finds fewer icons, so asking the site is offered as a choice, and then only the site itself or a server the page has used already. Icons are kept on disk only for bookmarks and pinned sites, because a folder of icons would otherwise be a list of visited sites.

### Sign-ins in databases are put back before the page looks
Opening a database makes later requests for it wait. So a script that runs before the page opens each kept database first and fills it, and the page then finds it complete. A database with files, or with keys that cannot leave the browser, is left out. Of a site with more than 40 MB, the largest parts are left out: they tend to be copies of what the site can fetch again, such as the text of articles, while what the user put there is small. Databases of more than 200 KB are given to a tab only when it is on its way to their site, so other pages do not have to read past them.

A site without accounts may hold the only copy of what the user gave it. So when the user gives a page a file and the page then stores more in the browser, the site is kept as after a sign-in, and a box says so.

### Menus may leave the page
Menus are part of the interface, which lies beneath the page, so the page is cut out around them. They used to be kept inside the page area for that reason, often far from their button. Now they open beside the button, wherever that is, and the cut follows the menu and its arrow. The shadow is drawn twice with the same numbers: by the interface beside the page, and by the native layer on it. **Cost:** the two have to be changed together.

### Few tools for newcomers, no change for others
Taking buttons away from someone who knows where they are is worse than a full bar. The short bar is therefore only the start for new users. *More* lists the rest, so nothing has to be remembered.

### Passwords pass the browser by
Apple lets only approved browsers fill passwords into pages. So the browser opens a system sheet with two fields that password managers know, and hands what is entered from there to the page's isolated script. It never goes through the Go side, the interface or the AI, so there is nothing to keep or to leak. **Cost:** one step more than in Safari.

### Hidden text is dropped, not judged
Whether a hidden sentence is an attack cannot be decided reliably. Whether the user can see it can. Labels for screen readers are hidden in the same ways, so pieces of up to 80 letters stay, marked as hard to see.

### A language cookie only where a site has none
Setting it each time would undo a choice made on the site. Front pages are swapped once for each site, so going back works.

### The browser calls itself Safari
Websites are told "Safari", as from any WebKit browser. An own name would be more honest, but very few people would have it, so it would work like a name tag across sites, and some sites turn away names they do not know. Adverts that build on the name are removed instead.

### Staying signed in is the default now
It was off until chosen, which was the most private and, in daily use, mostly a nuisance: people signed in again and again and did not find the choice. Now a sign-in is kept unless the user says no to a question that cannot be missed. Banks are the other way round. A password is taken as the sign of signing in, and the page after it, once it no longer asks for one, as its success. **Cost:** more is on disk, encrypted, and a kept Google sign-in is there in every tab.

### An update is not quitting
Sign-ins end when the browser quits. An update also restarts it, but the user did not mean to leave. So the sessions of open tabs travel in one encrypted file, which the new version deletes before it opens anything and ignores after ten minutes. Versions from before this exists would leave the file, so going back to one of them signs the user out. **Cost:** a tab that was asleep brings its cookies but not its local storage.

### Notes lie beside the page, not on it
A note stuck onto the page itself would look nicer, but it would be part of the page: the site could read it, and so could the AI, which reads pages. So notes are drawn by the interface in a strip of their own. **Cost:** the page gets narrower while they show, and in a small window there is no room for them.

### What was removed is thrown away out of reach
The ball of paper is made from a picture of the removed part, which can show a frame of another site. It is drawn in a closed shadow root, so the page cannot read that picture.

## Testing

- **Unit tests** cover policy, consent, routing, bookmarks, cookie rules and settings, and run with Go's race detector.
- **`make e2e`** drives the real app and real WebKit against local test pages, with a scripted stand-in for the AI. It includes hostile pages, hidden frames and dragging the bars.
- **Not covered:** the behaviour of real models, and real mouse input in the browser's own interface. See [TODO](../TODO.md).

## Open questions

- Should kept sign-ins require Touch ID? Safer on a shared Mac, but it interrupts long tasks.
- On Windows, should secrets use the TPM, with the same rule of no plaintext fallback?
