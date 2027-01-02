<p align="center"><img src="internal/ui/icon.png" width="128" alt=""></p>

# Kuwait Cocktail

A private macOS browser with an AI sidebar that can operate it for you. Written in Go on WebKit, the engine Safari uses. The AI runs on your own [OpenRouter](https://openrouter.ai) account, with any model you choose.

**[Download for macOS](https://github.com/jamalxcode/kuwaitcocktail/releases/latest)** · [Design discussion](docs/DESIGN.md) · [To do](TODO.md) · [Changelog](CHANGELOG.md)

![Kuwait Cocktail with the start page, tools bar and AI sidebar](docs/images/browser.jpg)

## Download

Get the `.dmg` from [the latest release](https://github.com/jamalxcode/kuwaitcocktail/releases/latest), open it and drag the app to Applications. It runs on Apple silicon and Intel Macs with macOS 14.5 or later. The API key can only be saved on Macs with a Secure Enclave.

The app is not signed by a registered Apple developer, so macOS refuses to open it the first time. Go to *System Settings → Privacy & Security*, scroll down and press *Open Anyway*.

To update, press the update button in the tools bar or choose *Check for Updates…* in the app menu, then *Restart now*. Your key, bookmarks and settings stay. Versions before 0.6.0 cannot update themselves: quit the app and replace it with the new one.

## Build and run

Needs macOS 14.5+, Go 1.26+ and the Xcode command line tools. Everything builds locally.

```bash
make run        # build for this Mac and open it
make dmg        # universal (Apple silicon + Intel) disk image
make test       # unit tests
make e2e        # drives real WebKit with a scripted AI; nothing leaves the machine
make blocklist  # refresh the tracker, ad and banner lists; needs a rebuild afterwards
```

Output goes to `build/`. Builds are ad-hoc signed, so other Macs show a warning the first time (see above). Set `IDENTITY="Developer ID Application: …"` to sign properly.

On first launch, paste an OpenRouter key in the sidebar.

## The AI

Ask a question and the answer comes in the chat, with links when they help. It searches and reads pages out of sight, in signed-out tabs that share nothing with yours, and closes them afterwards. Or give it a job: it can open, read, switch and close tabs, click, type, fill forms, choose options, scroll, use frames and pop-ups, answer page dialogs, control video, take screenshots and run scripts. Type while it works to add a question or redirect it; ⌘. stops it. Long tasks start with a short plan that you approve or change.

**Choosing models.** Choose *Automatic*, *Fast*, *Smartest* or *Private on this Mac*, or press *All AIs*. With *Automatic*, a small router model reads your request and passes it to the model you assigned to that kind of work: quick, browsing, research, deep thinking or vision. A working model can hand over midway when it gets stuck or needs to see the page. AIs that your privacy settings block stand apart at the end of the list.

**Better suggestions.** Settings shows how often each model worked for you, with its average cost and time, and suggests another when your own results favour it. Answer *Did this work?*, which is asked now and then, to correct the count. Only these numbers are kept, encrypted on this Mac; nothing about the tasks.

**Money.** Under the chat, for a task of 10 cents or more, near a limit, or when you point at the line: the cost of this task, what the key spent this month, and what is left. The last two are asked of OpenRouter when a task ends or a key is saved. If your key may not see the account's balance, only its own limit is shown.

**Before you press the button.** Each form shows the expected cost, worked out from the prices OpenRouter publishes and what you filled in. Where there is no published price, it says so, and tells what your last one cost.

**Spending limits.** A monthly limit (off by default, in Settings) covers chat, forms and everything else. It counts what the key spent this calendar month, in this browser or anywhere else, and going over it needs your OK. When one task has cost $1 (change it in Settings), the AI pauses and asks whether to keep going. The cost is what OpenRouter reports after each step, so a task can pass the limit by one step. Claude models also get prompt caching, which makes repeated context cheaper.

**AI bar.** The top of the panel shows your pinned AIs, then the eight used last, chat and specialized ones alike. Click one to switch; its pin keeps it first. The list is in your settings; *Erase everything* removes all but the pinned ones.

**Images, video, speech and more.** The tabs at the top of the model list choose the kind of AI. Each model other than a chat model has a form, made from what OpenRouter says it accepts, and its result appears in the panel. The four dots in the panel go back to choosing. Decision, Embeddings and Rerank are under *Advanced*.

| Tab | You fill in | You get |
| --- | --- | --- |
| Images | A description, and pictures to edit | Pictures |
| Video | A description, first and last pictures, length, shape | A video, after a few minutes |
| Speech | Text and a voice | An MP3 file. Long texts are read in parts and joined |
| Music | A description, and words to sing | A song, with its words |
| Transcription | A recording | Its text, with times or speakers if the model can |
| Decision | A question, the kind of answer, and what to judge | The answer with its odds |
| Embeddings | Texts | How close they are in meaning, and the numbers as a file |
| Rerank | A question and texts | The texts in order of relevance |

**Use the page you are on.** The forms for images, speech and music start with the page in front. *Whole page* puts its text in the form and sends nothing yet. *Summary* has your *Quick* model sum it up first, as a picture to draw, words to hear or lyrics to sing; it asks before sending the page. Either way you can change the text before you press the button. Menus, ads and anything you typed into the page are left out. Under *When it is ready*, a recording or song can play by itself or be saved to a file.

Files can be chosen, dropped or pasted, up to 25 MB each. Most video models take a starting video or sound only from a public https address. Results stay in memory until you clear the chat; *Save* keeps one. These models follow the monthly limit, not the one per task: each press of the button is one request, its cost is shown with the result, and it is never repeated automatically.

**Or just ask.** “Make a picture of this page”, “Read this aloud” or “Draw a cat on a boat” in the chat opens the form of a fitting AI, filled in and with its cost. This is recognized on your Mac. *Ask the chat instead* sends your words to the chat model.

**Passing results on.** *Send to…* under a result or an answer hands it to another AI: a transcript to the chat for a summary, a picture to a video model.

**Comparing.** The two-page button under the message box asks two or three AIs the same question and shows the answers side by side. Only the question is sent. *Continue with this* carries on with the one you prefer.

**Speaking.** The microphone button records until you press *Done*, and then sends the recording to the transcription model it names. *Cancel* sends nothing. One recording holds 13 minutes; then the microphone goes off and says so. Closing the window or erasing everything ends it too. The recording is never saved. A transcription form can record too.

**Undo.** Steps the assistant took can be taken back one by one, or all at once with *Go back to before*: typing, choices in lists, moving between pages, opening or closing tabs. What was sent, bought or deleted on a site cannot be.

**Selected text.** Select text on a page for *Explain*, *Translate* and *Ask*, or right-click and choose *Ask AI*: explain (⌃⌘E), translate (⌃⌘T), rewrite (⌃⌘R) or your own question (⌃⌘A). The site needs your consent as always.

**AIs on this Mac.** With [Ollama](https://ollama.com) or LM Studio running, press *Find* in Settings. Its models then appear under *This Mac* in the model list. They need no key and cost nothing, and what you ask them never leaves the Mac. Only addresses on this Mac are accepted. Small models may not manage to operate websites.

**Keeping chats** is off by default. When on, chats are stored encrypted without page content, pictures or recordings, and the speech-bubbles button in the panel opens them again. Consent is not kept, so a reopened chat asks again before site content is sent.

**Staying in charge.**

| Mode | Asks before |
| --- | --- |
| Asks before big actions (default) | Buying, sending, posting, deleting, submitting forms, passwords, scripts, local network addresses, and any button it cannot tell is harmless |
| Asks before every action | Everything that changes something |
| Full control | Nothing, apart from the exceptions below |

In every mode, **bank, payment and email sites** ask before each action, and **terminal commands** ask unless they only look (such as `ls` or `git status`). Banks and email sites are recognised by a list and by words in their address, so an unusual one can be missed.

The browser decides this from the actual control on the page, not from what the model says. Ordinary links, fields, menus and buttons such as *Next* or *Show more* go through; everything else asks. For buttons that are merely unknown you can choose *Allow such actions here for this task*. Paying, sending, deleting and the like are always asked one by one.

This is a strong check, not a guarantee. A dishonest site can label a harmful button "Next" or hide an action behind an ordinary link. Use *every action* on sensitive accounts.

## Terminal and remote computers

**Terminal** (⌥⌘T, or the tools bar) opens your shell in a tab, with the font, colours and cursor of your default profile in the Mac's Terminal app. Text gets smaller if 80 characters would not fit. The assistant can read it after you agree, and run commands there; you see each command first unless it only looks. Closing the tab ends what runs in it.

**Remote computers** (⌥⌘R) opens a terminal on another Mac, Windows PC or Linux computer with the system's own `ssh`, over the network or a direct cable. Type `user@computer`, or pick one under *Nearby*. Opening the page looks for computers that announce themselves; *Scan every address* also tries each address on your own network, which finds most PCs with remote login on. Use it only on networks you may scan. Saved ones are encrypted. Passwords go to `ssh` and are not saved.

- Mac: turn on *System Settings → General → Sharing → Remote Login*.
- Windows: add *OpenSSH Server* in *Optional features* and start its service.
- **See screen** opens the Mac's own Screen Sharing app. It works with Macs that have Screen Sharing on and PCs with a VNC server, not with Windows Remote Desktop. The assistant cannot see or control that window.

## Bookmarks

One button in the address bar (⌘D), four choices:

| Choice | What happens |
| --- | --- |
| Keep forever | Stays until you remove it. The menu then also offers **Stay signed in here** |
| Save for later | Waits on the start page until you open it again |
| Visit once | When the tab closes, its cookies and data go at once, the visit is not counted and the tab cannot be reopened |
| Forget completely | Removes the site's bookmarks, visits, cookies and stored data, and closes its tabs. Asks first |

Below them: **Remind me** (tomorrow, next week or a date; shown from 9:00 while the browser is open), **Find similar websites** (sends only the site's name and the request to the AI), and **Never save automatically**.

Typing in the address bar suggests matching bookmarks and open tabs. Nothing is looked up online.

The rest is automatic. A website you visit twice, at least 30 minutes apart, is bookmarked; one you then ignore for 90 days is removed. Most visited come first, and the same page is never saved twice, whatever its tracking parameters. Pages the AI opens, your search engine and stops under 4 seconds do not count as visits.

**Folders and order.** Drag a bookmark to another place, or onto a folder. Right-click one to rename, file or remove it; the bookmark menu can file the page too.

**Import and export** are in Settings. Import reads Safari, Chrome, Opera, Opera GX, Firefox, Edge, Brave, Vivaldi, Arc and Chromium on this Mac, or an exported bookmarks file. It reads only bookmarks, only when you press the button, and skips those you have. macOS protects Safari's: if it refuses, use *File → Export* in Safari and import that file. Export writes the standard HTML file, which is not encrypted.

## Start page and My website

- **Start page** (the house, ⇧⌘H) is also what new tabs show. It needs no account.
- **My website** (the heart, ⌃⌘H) opens a website you choose. The first press asks for it; right-click to change it.

![The start page](docs/images/start.jpg)

- **One bar.** It takes addresses, bookmarks, searches and questions. The first line under it says what Enter will do; ↓ picks another.
- **Shortcuts** follow what you use: sites you visit often come forward, unused ones fade. Drag one to pin it, or press *Edit* to add, remove or lock them.
- **Widgets:** Daily brief, Continue browsing, Quick notes, Today, AI models, Market watch, Explore, Prayer times, Bookmarks, Your websites (sorted into groups such as AI, Shopping and Finance), Countdown, World clock and shelves of your own. Drag one by its title, resize it by its corner, and double-click the title to collapse it. The ⋯ on each does the same from the keyboard, and holds its options. *Add widget* brings back hidden ones. ⌘Z takes back any change to the widgets, ⇧⌘Z does it again.
- **Layouts:** Work, Leisure, Minimal and Custom each keep their own arrangement. What the widgets hold is the same in all. The lock keeps a layout as it is.
- **Off until you turn them on:** weather (Open-Meteo), prices (Yahoo Finance) and today's appointments (this Mac's calendar; macOS asks you first).
- **The gear** adds a name to the greeting, if you want one, and turns off anything the page does by itself: colours by the time of day, the greeting, shortcuts that follow use, the order of news, groups, surprises, and questions going to the AI. *Settings → Start page* has all of this too.
- **Continue browsing** lists pages you looked at and tabs you closed. They are forgotten when you quit, unless you choose *Keep for a week after quitting* in its ⋯ menu.
- **News.** Reports of the same thing become one story; *+3 reports* shows how others tell it. Stories that many outlets carry, or that are about your country and its neighbours, come first. *Breaking* means at least three known outlets within 90 minutes.
- **Brief me** has the chosen AI (or the quick one, with *Automatic*) sum up the headlines on the page. It says what is sent and the highest cost first.
- **Prayer times** are worked out from the sun's position, for the city of this Mac's time zone or one you pick. They can differ by a minute or two from the official table.

## Tools for the page

- **Websites in your language.** Sites are asked for the first language of this Mac, or the one under *Settings → Websites in*. LinkedIn goes by your country instead, so the browser gives it its own language cookie. On other sites that open in another language, the browser opens the front page they offer in yours, once. Some shops, such as AliExpress and Shein, still choose by country; change it on their page.
- **Sign-ins from a password manager.** On a page with a password field, *Fill in password* in the address bar (⇧⌘\) opens a box that Apple Passwords or 1Password can fill. What is entered goes straight into the page. It never reaches the interface, the AI, the ledger or the disk. It works on encrypted pages only, and not in frames.
- **Notes beside a page** (⌃⌘N, or *Notes* in the tools bar) belong to the website and come back with it. Write, recolor and remove them in the strip next to the page; the ✕ puts them away until you press the tool again. ⌘K finds them by their words. In a small window there may be no room for the strip.
- **Ask across all open tabs.** The assistant reads them after one question that names the sites, and links each claim to its page. Bank, email and *Visit once* tabs and terminals are left out.
- **Offers in the address bar.** *Translate* on a page in a language that is not among the languages of this Mac, *Archived copy* when an article asks for a subscription, *Allow copying* when a site stopped you. The browser notices this on your Mac. Right-click an offer to be rid of it, for a language also for good.
- **Command palette** (⌘K) finds tabs, bookmarks, settings and actions by name.
- **A site that is stuck** where you stay signed in: click the key in the address bar and choose *start it again*. After you agree, what it stored is removed and its front page opens for a fresh sign-in.
- **Work in the background** shows as a ring on its button and on its tab, with a percentage where that is known, and ends with a tick. If the button is not in the tools bar, *More* shows it.
- **Translate** (⌃⌘L) replaces the text of the page with a translation by the quick AI. Text that appears later needs *New text*. Text in pictures and in frames from other sites stays.
- **Archived copy** (⌃⌘Y) opens the newest copy in the Internet Archive. Some sites keep their pages out of it.
- **Copying and right-click** can be given back with *View → Allow Copying and Right-Click*, until you quit. The setting for all sites breaks apps with a menu of their own, such as maps and online documents.
- **Full-size pictures** are in the same menu as video (⌥⌘S).
- **Documents.** Ask about a PDF in a tab, or attach PDF, Word, RTF, text, tables, code and pictures of up to 40 MB with the paper clip or by dropping them. About the first 240,000 letters are sent.
- **Sources.** A link in an answer can carry the words it rests on. Pressing it opens the page at those words. A red underline means the words are in nothing the AI read.

## Moving to another Mac

*Settings → Save a backup* writes your bookmarks, notes, settings, start page and saved computers to a file encrypted with a password you choose. It never holds the API key, sign-ins, tabs or chats. Restoring adds the bookmarks, notes and start page and replaces the settings. A forgotten password cannot be recovered.

## Bars and tabs

The button at the end of the tab bar arranges open tabs, and moves the tab bar (top or bottom) and the tools (left or right). Right-click any bar for the same and more, such as choosing the tools.

- **Bookmark bar**, under the address bar, once you have a bookmark. ⌘-click opens a bookmark in a new tab.
- **⌘-click** (or the middle mouse button) opens any link in a new tab behind this one: on websites, the start page, bookmarks, suggestions and links in the chat. With ⇧ held too, the new tab comes to the front. ⌘↩ does the same for what you typed in the address bar.
- **Several tabs at once.** The button at the end of the tab bar shows one tab, a grid, columns, rows, or the first tab large with the others above it. Up to twelve tabs are shown, and they always fill the space: from six on, columns and rows continue in a second line. The choice counts in every window, and with several windows open the same menu can also fit them on the screen. Click in a page to use it: the address bar, the tools and the AI follow. Choosing a tab that is not on screen puts it in place of the one in use.
- **Each page on screen has a bar of its own** when several are shown: its name, and a floating group of buttons with *Fit to box*, ⋯, *Open in a new window*, *Maximize* and, apart from them, *Close*. Point at one for a moment to read what it does. Back, reload and the rest are under ⋯ or a right-click, and in narrow boxes so are the buttons that do not fit. Drag the bar onto another page to swap the two, and drag the gaps between pages to change their sizes; a double-click on a gap makes all the same again. *Make big* (or a double-click on the bar) fills the space until you press it again. *Fit to box* zooms out until the page is as wide inside as in a window of its own. *Keep in place* holds a page where it is while others come and go. If all twelve are kept, another tab is shown alone until you go back. A loudspeaker appears when a page plays sound, and mutes only that page; *Mute* is in the menu of every tab too. Sizes and kept places last until you quit.
- **Tools bar**, on the left, with the name under each tool. Attach, Archive and Copying join it once you have used them three times. *Choose the tools* in its menu adds and removes any. *More* holds the others. *Telegram* opens its web version in a tab, or goes to the tab that has it. New users start with seven tools (*Settings → Keep it simple*).

- **The page in use glows** in the color of its tab while it gets what you type. While you type somewhere else in the browser, only a thin ring stays.
- **Small sounds.** Soft clicks when a tab closes, a download finishes, a page is pinned or something is removed for good. Off until you turn on *Settings → Small sounds*.
- **Tab menu.** Right-click a tab to reload, duplicate or pin it, close the others, or reopen a closed one. *Close other tabs* leaves pinned tabs, terminals and pages you typed into. Point at a tab for half a second for a small picture of it, made on the spot and not kept. A sleeping tab shows how it last looked, from memory.
- **Groups.** Right-click a tab to put it in a group or to group all tabs by website. Click a group's label to fold it, right-click it to rename, ungroup or close it. Tabs the assistant opens for a task get a group of their own.
- **Windows.** ⌘N opens another window. Right-click a tab to move it to its own. The assistant, bookmarks and settings are shared by all of them.
- **Downloads** (⌥⌘L) lists this session's downloads. Three go at once and the others wait; you can change that number. Pause, resume, try again, cancel, search the list, remove rows or clear it: the buttons at the top work on the rows you select, or on all. A paused file goes on where it was if the site allows it. Each download first asks where to save it.
- **Remove this for good.** Right-click an ad banner, a pop-up or anything else on a page. It goes at once, and every time you open that site. *Undo* is in the message; *Show again*, under the shield in the address bar and in Settings, brings back all you removed on a site. The list is encrypted on this Mac. Parts of a list, or with names a site makes up anew each time, go only until the page is opened again. In tabs that are visited once, nothing is kept.
- **Copy the text in a picture.** Right-click a picture and choose *Copy Text in Picture*. macOS reads it on this Mac. Only if the picture is not wholly on screen is it fetched once more from its site, as the ledger shows. *Translate* in the message hands the words to the AI.
- **Right-click a video** and choose *Save Video…* or *Save Only Its Sound…*. This also works where a site, such as X, lays a cover over its videos or has a menu of its own; hold ⇧ for the site's menu. In a feed, exactly the video you clicked is saved, in the best quality offered, named after who posted it, the first words and the day. On YouTube it also works on a video's picture in a list.
- **Save video and sound** (⌥⌘S, or the film button) lists what the page plays. *Save video* makes an MP4, *Save sound* an M4A. Files and HLS streams are fetched directly. Players that are fed in parts, as on YouTube and most large video sites, are saved as they play: the page starts over and runs through by itself, without sound and as fast as the site sends it, then goes back to where you were. Keep it open meanwhile. If a player does not go along, let it run and press *Save now*. Anything a site protects with DRM or encryption is refused. What you may save is between you and the site.
- **Record** is in the same menu: only the video, the whole page, or only sound. It films this browser's own window and nothing else, and keeps going when the window is covered. While you look at another tab, the last picture stays. The sound is everything this browser plays. macOS asks once for *Screen & System Audio Recording*. Protected video comes out black.
- **Float** a video over other windows with the button in the tools bar or ⌥⌘P, and keep browsing in any tab or app. Its own button for going back also brings its tab to the front.
- **Downloads have their own tab.** It opens when a download starts and shows how far each one is, its speed and the time left; the tab itself shows the percentage while you are elsewhere, and says when everything is done. A second download, one started while the AI works, or a video saved as it plays opens it behind your page. Closing the tab does not stop anything. *Downloads* in the tools bar (⌥⌘L) brings it back, and *Settings → Show downloads in a tab* turns the automatic part off.
- **Torrents.** Click a magnet link or a .torrent file, paste a magnet link in the address bar, or choose *Add torrent* in Downloads. They stand in the same queue as everything else. Nothing is sent before you press *Download*. From then on, everyone sharing the torrent can see your IP address, and the parts you have are passed on until yours is complete; then sharing stops. Pieces collect in a folder ending in `.kctorrent` next to the place you chose. If you quit halfway, start the same torrent in the same place to continue; *Cancel* deletes them. Only torrents over TCP with version 1 links work.

Drag either bar by its dotted handle to the top, left, right or bottom. Settings also sets the side, or hides them.

**Messages** appear below the address bar. A green edge means it worked, orange that it needs you, red that it failed. Many have a button that puts it right. They stay while you point at them; a click sends them away.

Each site has its own colour and letter, used on its tab and bookmarks. Its icon replaces the letter when the page itself holds one; *Settings → Icons of websites* can also ask the site for it, or keep the letters. Tabs with equal titles also show the site, and a ghost marks *Visit once*.

## Privacy

- **Nothing goes to the AI unannounced.** The first time the AI needs a site, you are asked; until you agree, not even a button label from it is sent. Content embedded from other sites is left out unless you agree to that site too. Public pages the AI looks up in signed-out tabs hold only what anyone can see, so they are sent without asking and listed in the ledger; *Settings → Ask before public lookups* asks once per task instead. Your own tabs, your local network, and any page where someone typed a password, always need their own. Consent is per AI company: if a task moves to a model from another one, you are asked before the chat goes along. The **privacy ledger** (⇧⌘L) lists every request the browser sends, with its exact contents. Files you attach to a form are listed by name and size.
- **Pages that try to trick the AI.** Text hidden from you (too small, off the page, see-through or in the colour of its background) is left out of what the AI reads once it is longer than a label, and invisible letters are removed. A button whose label says something else than it shows is given with both. A page cannot pose as you or the browser. No filter catches everything, which is why big actions still ask you.
- **Moving data between sites.** Once the chat holds content from one site, you are asked before the AI puts longer text into the address or fields of another site you did not name. Very small amounts can still slip under the limit.
- **Personal details** on pages and in terminals (emails, phone numbers, ID numbers, cards, bank accounts) are replaced with labels such as `[email-1]` before anything is sent, and covered in screenshots. The AI can fill them in without seeing them, and asks you if it must see one. What you write in the chat is sent as written. Detection goes by pattern, so names and street addresses are not hidden, unusual formats can be missed, and text inside pictures is not recognised. *Settings → Hide personal details* turns it off.
- **Passwords and card fields** are replaced with "secret, filled" before a page is read. Frames from sites you have not agreed to are covered with grey.
- **Cookies** and all site data live in memory, except where you stay signed in. They are removed a few minutes after no tab is on that site (1 to 60, default 5), when its tab closes, and at quit. Different sites opened in separate tabs get separate cookie jars. Third-party cookies and about 12,000 tracker hosts and paths are blocked; the list is built in and never downloaded by the browser. Trackers that are on no list, or that a site runs itself, can still get through. If the blocker cannot start, pages are not opened.
- **Ads** are stopped before they load, and the boxes they leave are closed. A site's own promotions may stay.
- **Cookie banners** are hidden. Where one has a button that refuses, the browser presses it, and never anything else. A page that seems stuck may be waiting for its banner.
- **"You are using Safari".** To websites the browser looks like Safari, because it uses the same engine, and because a rare name would make you easy to recognize and get you refused on some sites. Adverts that use this to sell another browser are removed while ads are blocked.
- **Disguise.** Sites can recognize a computer by how it draws pictures and makes sound. WebKit adds noise to both, as in Safari's private windows, different for each site and session, and reports the size of the page as that of the screen. Your IP address, language and time zone stay visible, so this is not anonymity.
- The shield in the address bar turns any of these three off for one site. Those choices are kept encrypted.
- **Staying signed in.** After you sign in to a site, it still knows you the next time you open the browser. A box says so and lets you say no, and a site you said no to is not asked about again. Banks and payment services are kept only if you say yes. The site that took the password is kept too: signing in to YouTube keeps Google, which signs you in to its other sites as well. Their cookies, local storage and small databases are kept encrypted, like the API key, and used in all tabs except *Visit once*. Anyone using this Mac under your account is signed in too. The key in the address bar says *Kept*, *Not saved* or *Forgotten when you quit*, and changes it. *Settings → Stay signed in* can ask each time or leave it to you, and lists the sites; *Erase everything* signs you out of all of them. Sign-ins are written down about every 20 seconds while a site is open, and when you quit.
- **Sites that save in the browser.** Some sites have no accounts and save what is yours only in the browser, such as a feed reader with your list of feeds. Once you give such a site a file, it is kept like a sign-in, and a box lets you say no. For others, use *Keep what it saves* under the shield in the address bar. Each site can keep up to 40 MB; of more, the largest parts are left out.
- **Signing in again.** When a site you stay signed in to has signed you out, *Sign in again* in the address bar goes to its sign-in page and opens the box for Apple Passwords or 1Password by itself.
- **Reopening tabs** after quitting is off by default. When on, the addresses and titles of open tabs are kept encrypted. *Visit once* tabs are never included.
- **The address bar** names the page on screen. While a page tries to load another site, its own address stays.
- **Dangerous and fake sites.** Every address is checked on this Mac before it opens; nobody is asked about it. The lists are [HaGeZi's](https://github.com/hagezi/dns-blocklists) (GPL-3.0), downloaded once a day from GitHub and, for brand-new sites, jsDelivr. They see your IP address and nothing else, and each download is in the ledger. Their makers do not sign them, so the browser relies on HTTPS, refuses a list that is suddenly small, and never lets one block a well-known site. Other checks look for mistyped addresses, lookalike letters and well-known names in the wrong place. Short links are looked up without cookies, and that lookup is in the ledger. *Open anyway* is remembered until you quit, *Always allow* is kept encrypted. All of it can be turned off in Settings.
- **Only when you ask or turn it on.** *Archived copy* tells archive.org which page you want. *Skip sponsors* sends sponsor.ajay.app the first four letters of a hash of the video, which many videos share. *Load links ahead* lets the site you are on know which of its links you pointed at. The first two are in the ledger; the last is part of the page's own traffic, as its pictures are.
- **Updates.** Once a day the browser asks GitHub for this project's changelog and lights up the update button in the tools bar if there is a newer version. Pressing it downloads that version from GitHub, checks the developer's signature, and installs it when you press *Restart now*. Nothing is downloaded or installed until you press. Each request is listed in the ledger and sends nothing about you beyond your IP address. *Settings → Look for updates every day* turns the daily check off; the button still works. Open tabs and the sessions in them, signed in or not, are handed to the new version: encrypted, read once and deleted as it starts. *Visit once* tabs are not. The version before is kept: *Go Back to the Earlier Version…* in the app menu returns to it, and if a new version fails to start twice, the browser offers that by itself.
- **OpenRouter routing** asks for zero-data-retention providers that do not train on requests. Both are on by default. No video model and few image models offer zero retention; their forms say so and need your permission for each request.
- **Bookmarks** are encrypted on disk the same way as the API key. To notice a second visit, the file also lists the names of sites visited once and when, for up to 90 days; no page addresses or titles. *Settings → Bookmark websites I visit twice* turns this off and deletes the list; *Erase everything* deletes the list too. On a Mac without a Secure Enclave, bookmarks last only until you quit.
- **Notes beside pages** are encrypted on disk in the same way, with the name of the site. They are drawn by the browser next to the page, so the site cannot read them or know of them, and they are never sent to an AI. *Erase everything* keeps them, like bookmarks; *Settings → Notes beside pages* deletes them.
- **The start page** learns on this Mac only. It keeps how often and when you last used a site, and words from page titles, encrypted in `start.sealed`; no addresses of pages. Half of a count is gone after two weeks, half of a word after three. Searches, *Visit once* tabs, pages the AI opens and devices at home are left out, and mail, bank, chat and health sites count as visits only. *Settings → Learn what I use* turns it off and forgets it; *Erase everything* clears it too, and *Forget completely* removes that site's count.
- **News** comes straight from the publishers (hnrss.org for Hacker News) and from news.sala.company, which gathers headlines of many more, without cookies, at most every half hour while the start page is open. They see your IP address. The topics you choose decide what is fetched, never what you read, and each time is in the ledger. The last headlines are kept encrypted in `news.sealed`, so the page has some at once; *Headlines ready at once* turns that off. *Settings → News on the start page* turns it all off. Pictures are fetched only for the four stories most outlets carry, whatever you read.
- **Weather, prices and appointments** are off until you turn them on. Open-Meteo gets the middle of your chosen city to about ten kilometres. Yahoo Finance gets the symbols you watch. Both see your IP address, get no cookies, and are in the ledger. Appointments, the list for today and a name you write never leave this Mac.
- **No list of visited pages on disk unless you ask for one** (*Continue browsing* can keep a week, in `recent.sealed`), **and no telemetry, crash reports, search suggestions or favicon lookups** (unless you let it ask sites for their icon). On disk: your settings (`~/Library/Application Support/Kuwait Cocktail/settings.json`), encrypted bookmarks (`bookmarks.sealed`), sign-ins, tabs and chats if you chose to keep them (`signins.sealed`, `storage.sealed`, `databases.sealed`, `tabs.sealed`, `chats.sealed`), icons of bookmarked and pinned sites (`icons.sealed`), saved computers and model results (`computers.sealed`, `results.sealed`), downloads you accept, window size, WebKit's compiled block list, and the encrypted API key.
- **Fraudulent-site warnings are off**, because they send partial hashed addresses to a safe-browsing service. Turn them on in Settings if you prefer that protection.

### How the API key is stored

`~/Library/Application Support/Kuwait Cocktail/openrouter.sealed`, encrypted with CryptoKit AES-256-GCM. The AES key is derived from a key that lives inside this Mac's Secure Enclave and a one-time key, so the file cannot be opened on another Mac. No keychain, Touch ID, password or sync is involved.

- It opens once the Mac has been unlocked after starting up, so long tasks continue while the screen is locked.
- It is decrypted for each request to OpenRouter and not cached. The UI never receives it back, and it is never in the ledger or an error message.
- If there is no Secure Enclave (Intel Macs without a T2 chip), saving fails with an explanation. There is no plaintext fallback.
- It protects the file, backups and a stolen disk. Because unlocking is automatic and the keychain is not used, macOS does not tie it to this app: malware already running as you, on this unlocked Mac, could ask the enclave to open it too. Set a spending limit on the key at OpenRouter.
- Go and WebKit cannot guarantee that every temporary in-memory copy is erased immediately after use.

Websites you visit still see your IP address and make their own requests. The shield in the address bar shows which other sites a page contacted.

## Shortcuts

⌘T new tab · ⌘N new window · ⌥⌘L downloads · ⌥⌘S save or record · ⌥⌘T terminal · ⌥⌘R remote computers · ⌘L address · ⌘K command palette · ⌃⌘L translate · ⌃⌘Y archived copy · ⌘O attach a file · ⇧⌘\ fill in a password · ⇧⌘H start page · ⌃⌘H my website · ⌃⌘S summarize · ⌘E AI sidebar · ⌘. stop AI · ⌘D bookmark · ⌘F find · ⇧⌘T reopen tab · ⇧⌘L ledger · ⇧⌘B bookmark bar · ⇧⌘K tools bar · ⇧⌘⌫ erase everything

## Code

| Path | What |
| --- | --- |
| `internal/platform` | The only OS-specific code: window, web views, input events |
| `internal/platform/vault` | Secure Enclave key storage (Swift, for CryptoKit) |
| `internal/page/page.js` | Reads and operates pages from an isolated JavaScript world |
| `internal/agent` | Model loop, tools, router, approval policy, OpenRouter client |
| `internal/adblock` | EasyList filters as WebKit rules |
| `internal/browser` | Tabs, cookie jars, commands from the UI |
| `internal/bookmarks` | Bookmark rules: visits, clean-up, reminders, folders, import and export |
| `internal/privacy` | Ledger and cookie expiry |
| `internal/ui` | The interface: a page, a style sheet and the scripts in `js`, put together into one self-contained page |

### Windows port

Implement `platform.Host` and `platform.Secrets` (see `platform.go`) in a `windows.go`; everything else is portable. Apple does not ship WebKit for Windows, so the practical engine there is WebView2 (Chromium), which has equivalents for isolated worlds, in-memory profiles, screenshots and input. `assets/Kuwait-Cocktail.ico` is ready for it.

### Making a release

Set `VERSION` in the `Makefile`, add the version to `CHANGELOG.md`, then run `make test e2e release`. Push the code and attach both the `.dmg` and the `.dmg.sig` to a GitHub release tagged `v` plus the version. The update button reads the newest version from `CHANGELOG.md` on `main`, so publish the release at the same time.

`make release` signs the disk image with the private key in `~/.config/kuwaitcocktail/update.key`, which is never in this repository. Keep a backup: if it is lost, existing copies cannot accept another update and must be replaced by hand. A fork needs its own key (`go run ./cmd/sign -new`) in `internal/browser/install.go`.

## Tracker, ad and banner lists

`internal/browser/blocklist.txt` and the two lists in `internal/adblock` are derived from [EasyList and EasyPrivacy](https://easylist.to) (with its cookie list) by The EasyList authors, used under [CC BY-SA 3.0](https://creativecommons.org/licenses/by-sa/3.0/), and stay under that licence. They are as new as the build; `make blocklist` refreshes them.

## Icons

All icons in the browser are 3D scenes rendered on a Mac with `swift assets/icons/render.swift internal/ui/icons`. Run it again after changing the script. The app icon and logo come from `assets/logo/cocktail.webp`; `swift assets/logo/make.swift` makes every size.

## Terminal emulator

MP3 files are made with [shine-mp3](https://github.com/braheezy/shine-mp3), used unchanged under the GNU Library General Public License, version 2 ([text](licenses/shine-mp3.txt)).

Torrents use [rain](https://github.com/cenkalti/rain) under the MIT licence.

`internal/ui/xterm` is [xterm.js](https://xtermjs.org), used under the MIT licence in that folder. It is built in, not downloaded.

## Known limits

- Cost estimates use published prices. Video models priced by token show no figure until you have used them once.
- Staying signed in covers cookies, local storage and up to 40 MB of databases per site. A site that ties its sign-in to a key that cannot leave the browser, or keeps it on another company's domain, will still ask again.
- No extensions, no passkeys, and no passwords filled directly into pages (Apple restricts those to approved browsers). The box for sign-ins is the way around the last one.
- Uploading a file always opens the file picker for you; the AI cannot choose files.
- *Forget completely* cannot remove a site from the back button of another open tab. The current chat and ledger may still mention it until you quit or erase.
- A terminal stays in the window it was opened in.
