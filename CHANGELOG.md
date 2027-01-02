# Changelog

## 0.22.0 – 2027-01-02

- **A download queue.** Three downloads go at once and the rest wait for their turn; choose 1 to 10 in the list or in Settings. *Pause* and *Resume* go on where the file was, also after a lost connection, if the site allows it. *Start now* skips the queue, *Try again* repeats one that failed. This covers files, videos, sounds and torrents.
- **A new Downloads page** with a search field and four buttons: pause, resume or try again, remove from the list, and clear what has ended. They work on the rows you select (⌘ and ⇧ select several), or on all of them. Removing from the list leaves finished files alone.
- **Torrents are part of it.** *Add torrent* on the Downloads page takes a magnet link or a .torrent file. Torrents wait, pause, go on and try again like every other download, and keep the parts they have in a pause. As before, nothing is sent until you agree.
- **TikTok videos are saved properly.** Before, a saved video could be a fraction of a second long, without sound, or the next one in the feed. The whole video now comes straight from TikTok in its best quality, also from further down the feed, while you go on watching.
- **Videos saved as they play** are the one you clicked, even when the page already loads the next one, and have their sound. If only part of a video arrives, the download says it failed instead of leaving a broken file. Several wait for each other instead of being refused.

## 0.21.0 – 2027-01-02

- **Notes beside pages.** Write sticky notes that belong to a website. They show up next to the page whenever you come back. The new *Notes* button in the tools bar (⌃⌘N) starts one, puts them away and counts them. Four paper colors, *Undo* after removing one, and ⌘K finds them. They are encrypted on this Mac, and neither the site nor the AI can read them. Backups include them.
- **The page in use glows** in the color of its tab while it gets what you type. When you type in the address bar, the assistant or a note, the glow goes out and only a thin ring stays.
- **Removing something for good is more fun.** It crumples into a ball and flies away, and the message counts everything you removed so far. Settings and the shield show the count too. With *Reduce motion* on, it just disappears.
- **Small sounds**, off until you turn them on with one switch in Settings: a tab closes, a download finishes, a page is pinned, something is removed for good.
- **Tab previews** come after half a second and now also for tabs on screen. A sleeping tab shows how it last looked; that picture is only in memory.

## 0.20.0 – 2027-01-02

- **New buttons above each page** when several are shown: one floating group, with *Close* apart from it. The button under the pointer lights up, and *Close* turns red. After 0.4 seconds a note says what a button does.
- *Make big* is now *Maximize*, and its sign changes to *Restore* while a page fills the space.
- In narrow boxes, buttons that do not fit move into the ⋯ menu. *Back* and *Reload* are there too.
- Bar and page now look like one card, with a line in the site's color between them.

## 0.19.2 – 2027-01-02

- No more empty box below a message. When a bar came in above the page while a message was showing, such as the bookmark bar at the start, the space made for the message moved down without it. The same is fixed for menus.

## 0.19.1 – 2027-01-02

- **Sites without accounts keep what you gave them.** A feed reader, for example, saves your list of feeds only in the browser. After an update that list was gone if the site had stored more than 3 MB, or if its tab was asleep. Now up to 40 MB per site come along, and of more than that, the smaller parts.
- **Kept after quitting too.** When you give a site a file and it saves what is in it in the browser, the site is kept like a sign-in, encrypted on this Mac. A box says so, and *No, forget it* undoes it. Banks are asked about first.
- For any other site, *Keep what it saves* is under the shield in the address bar.

## 0.19.0 – 2027-01-02

- **Remove this for good.** Right-click an ad banner, a pop-up or anything else you don't want, and it stays away on that site. *Undo* is in the message, and *Show again* under the shield in the address bar and in Settings. What you removed is kept encrypted on this Mac. Where a site gives a part no lasting name, it goes only for now, and the message says so.
- **Copy the text in a picture.** Right-click a picture and choose *Copy Text in Picture*. The words are read on this Mac; nothing is sent to an AI. *Translate* in the message passes them on if you want.

## 0.18.8 – 2027-01-02

- **Right-click saving works on YouTube**, on the video itself and on its picture in a list, in up to 1080p with sound. A list opens the video in a tab of its own, which closes when it is done.
- **No more waiting for the end.** Players that are fed in parts now run through by themselves, without sound, as fast as the site sends the video. Ten minutes take about one. Then the page is back where you were. Before, you had to let it play and press *Save now*.
- **One quality throughout.** A video whose player changed its quality on the way is made into one picture of one size.

## 0.18.7 – 2027-01-02

- **Right-click a video to save it.** *Save Video…* and *Save Only Its Sound…* are at the top of the menu, also on X and other sites that cover their videos or have a menu of their own. Hold ⇧ for the site's menu.
- **The right video in a feed.** Where a page has several, the one you clicked is saved. *Save video* under ⌥⌘S could take another one.
- **Better names:** who posted it, the first words and the day, when it is in a post.
- **Saved streams have their real length.** Some, such as those of X, were shown as twice as long.

## 0.18.6 – 2027-01-02

- **Two accounts at one site are no longer mixed.** With a site open in two tabs, signing in to a second account in one could bring cookies of the first into it, and the other way round. A site then could not tell who you were, and might stay at its logo. Each sign-in now stays whole, and the newest is the one that is kept.
- **A site that is stuck can be started again.** When a page where you stay signed in shows nothing for a while, a message offers *Start again*. It signs you out there, removes what the site stored and opens its front page. It is also under the key in the address bar.

## 0.18.5 – 2027-01-02

- **You can see when something is working.** From the first moment, the picture on the button turns inside a ring. The ring fills and shows a percentage once that is known.
- **Translating says what it is doing:** reading the page, waiting for the AI, then how many parts are ready.
- **The tab shows it too**, so you can look at something else meanwhile. A green tick appears when it is done, and a red cross if it failed.
- **The same everywhere:** translating, summarizing, tasks of the assistant, archived copies, full-size pictures, files, backups, downloads and updates. Messages about such work stay until it is done.
- The number on *Downloads* no longer covers its name.

## 0.18.4 – 2027-01-02

- **Messages look like the rest of the browser:** light and raised, with a picture, and below the address bar instead of over it. The edge is green when something worked, orange when it needs you, and red when it failed.
- **Many have a button that puts it right**, such as *Let it move*, *Add one*, *Add key*, *Try again* or *Close anyway*.
- They fade in and out, stay while you point at them, and go when you click them.

## 0.18.3 – 2027-01-02

- **Erase everything** also switches the microphone off. Words still being turned into text, a file still being read and a news brief on its way no longer arrive afterwards. Closing a window ends a recording made in it, too.
- **A recording that is full says so.** One holds 13 minutes; then the microphone goes off and what you said is kept for you to send or drop. Turning it into text can be cancelled.
- Cancelling a recording quickly no longer shows *Listening* again.
- A new chat never receives a question from the one before. A comparison that cannot start leaves your question in the box.
- **Saved computers** connect to their own address, also if that is the name of another saved computer.
- **Terminals** keep what you type while a program is busy, and tell you in the rare case that it is too much. One started again with Return keeps its size. A closed one takes no memory any more.
- Each window gets its own news brief.
- On the start page, ⇧⌘Z works after changing the layout.

## 0.18.2 – 2027-01-02

- **Erase everything** also clears a message you had not sent, a file waiting to go to another AI, and what was typed in the search boxes.
- With several windows, *Save video* and *Save picture* always save what that window's menu shows.
- **Restoring a backup** changes nothing if the backup can't be read or the settings can't be saved. Settings are replaced whole, with nothing left from before, and take effect at once. Sites you excluded from automatic bookmarks stay excluded.
- Turning the news off stops headlines and pictures that are on their way.
- Files given to an AI stay in the order you chose them.
- A tab drag that is broken off no longer goes on moving tabs, and the same for the width of the assistant.
- The line under the assistant tells what was sent also after the key is removed.
- Ended downloads that were cleared from the list take no memory any more. A backup password is counted in characters, also with emoji.

## 0.18.1 – 2027-01-02

- **Erase everything** now also stops a recording and anything being saved as it plays. What was recorded so far is saved where you chose; unfinished saves are deleted.
- Headlines on their way while you erase are not shown afterwards.
- Saving a video to another disk can no longer overwrite a file of yours that ends in `.part`.
- A site you open at the moment its old cookies are cleaned up keeps its sign-in.
- Going on with last time's tabs opens only those that are not open yet.
- A tab from last time that was never looked at can be reopened after closing it.
- With twelve tabs kept in place, a thirteenth is shown alone instead of taking a place.
- Pages to go on with are forgotten after a week also if you never quit.
- *Clear list* clears the downloads in every window. A drag that is broken off moves nothing.

## 0.18.0 – 2027-01-02

- **Every page in a grid, columns or rows has its own small bar** with its name, back, reload, open in a new window, make big and close.
- **Drag a page onto another** by its bar to swap them, and **drag the gaps** to make one larger. Double-click a gap to make all the same.
- **Fit to box** shrinks a page until its full width shows.
- **Keep in place** holds a page where it is.
- **Mute one page** with the loudspeaker on its bar, or any tab from its menu.

## 0.17.5 – 2027-01-02

- **Downloads open in a tab of their own** when one starts, torrents and saved videos too. It shows the percentage, speed and time left, and says so when nothing is coming in. The tab itself shows the percentage and when everything is done, so you see it from any page. *Settings → Show downloads in a tab* turns this off.

## 0.17.4 – 2027-01-02

- **⌘-click opens a new tab everywhere:** also where a website handles its own links, on words and pictures that only act like links, and for suggestions, trending words and saved pages in the browser itself. The new tab stays behind; with ⇧ it comes to the front. The middle mouse button does the same, and so does ⌘↩ in the address bar.
- **Bars that say "You are using Safari" and offer another browser are removed.** They are adverts. This browser can download torrents, whatever they say.

## 0.17.3 – 2027-01-02

- **Sign-ins are saved as you quit.** They were written down every 20 seconds, so one from just before quitting, or a cookie the site had just replaced, could be lost.

## 0.17.2 – 2027-01-02

- **You stay signed in where you sign in.** Sites still know you the next time you open the browser. Until now this was off until you turned it on for a site. Banks and payment services are kept only if you say yes. *Settings → Stay signed in* changes this.
- **Google is kept together with YouTube.** Signing in to YouTube happens at Google, and only YouTube's own part was kept. The same goes for Microsoft's sites, and for any site that sends you elsewhere for the password.
- **A clear question after signing in,** with Yes and No. A no is remembered.
- **A key in the address bar** says whether your sign-in is kept, could not be saved, or is forgotten when you quit.
- **Sign in again:** if a site has signed you out, one button goes to its sign-in page and opens the box for Apple Passwords or 1Password.

## 0.17.1 – 2027-01-02

- **Updates no longer sign you out.** Open tabs and their sign-ins are handed to the new version, encrypted, and that copy is deleted as soon as it starts. This works from this version on: the update to 0.17.1 itself is still done by the old version.
- **Stay signed in** appears in the address bar after you sign in to a site. Press it to stay signed in there after quitting too. Until now this was only in the bookmark menu.

## 0.17.0 – 2027-01-02

- **Websites in your language.** LinkedIn and others that go by your country now open in English, or the language you choose under *Settings → Websites in*.
- **Tabs side by side in every window,** and up to twelve at once. Grid, columns, rows and one large arrange themselves. With several windows open, the same menu fits them on the screen.
- **Videos are there at once** when you come back from another desktop or window. Pages that play with sound go on being drawn while they are out of sight, as long as they play.
- **Moving the tabs and tools** is easier to find: the button at the end of the tab bar now has *Tabs at the top* and *Tools on the right*.
- **Telegram** has a button in the tools bar.
- **Fill in password:** a box that Apple Passwords or 1Password can fill. It goes straight into the page; the browser and the AI never see or keep it.
- **Ask across all open tabs.** One question, one answer, with a link for each claim.
- **Start page:** headlines show at once, ⌘Z takes back changes to widgets, and there are two new widgets, Countdown and World clock. Settings has a part for the page.
- **Trick pages.** Text hidden from you no longer reaches the AI, nor do invisible letters, and buttons with a false label are shown as such.
- **Test my AIs** gives each AI four everyday tasks and names the best, fastest and cheapest, within the amount you choose.
- **Go back to the earlier version** from the app menu. If a new version does not start twice, the browser offers it by itself.
- **Shorter names** in the row of AIs, with the rest under *more*.
- **The ledger** puts what was sent first and groups routine checks.
- Tried on 25 well-known websites, LinkedIn, Google, YouTube, Amazon and Telegram among them.

## 0.16.1 – 2027-01-02

- **The start page matches the rest of the browser.** The search bar, notes and lists are pressed in, buttons and shortcuts stand out as keys, and widgets float like the assistant. Orange is the one colour for main buttons, and corners, text sizes and spacing follow one set.
- **23 new photoreal icons** for widgets, weather and news topics.
- **A calmer background.** The time of day is a light tint over the browser's own grey-green.
- **No name unless you write one.** The greeting used the first name from your Mac, on this page only. Now it uses none until you add one under the gear.

## 0.16.0 – 2027-01-02

A new start page.

- **Widgets you arrange yourself.** Drag, resize, collapse or hide them; the page saves as you go. New: Continue browsing, Today, AI models, Market watch and Explore.
- **Four layouts:** Work, Leisure, Minimal and Custom. Each can be locked, and all show the same contents.
- **One bar** for addresses, bookmarks, searches and questions. It shows what Enter will do.
- **A greeting** with the time, date and city, and a background that goes from peach in the morning to purple in the evening.
- **Shortcuts** start with eight well-known sites and then follow what you use. Lock them if you like them as they are.
- **Websites in groups.** Sites you use are sorted into AI, Shopping, Social, Finance, Entertainment and others. Right-click one to move it.
- **News with pictures**, for the four stories most outlets carry, whatever you read.
- **Surprise me:** websites, facts, photographs and tools from a list inside the browser.
- **Weather, prices and appointments** stay off until you turn them on.
- Everything the page does by itself can be turned off under its gear.
- Changed: the order of cards from earlier versions is not carried over. Notes, pins and shelves are.
- Fixed: website icons that arrived late did not show on an open page.

## 0.15.2 – 2027-01-02

- **A new icon and logo:** a fruit cocktail in a round glass. It is the app's icon, the logo on the start page and empty tabs, and the picture in the README.

## 0.15.1 – 2027-01-02

- **Menus float and show where they came from.** Every menu, tip and tab preview has a clear edge and a deep shadow, opens right next to its button, and points at it with a small arrow. The button stays outlined while its menu is open. Menus may now lie over the assistant and the bars, so they no longer have to open away from their button.
- Fixed: with tabs side by side, menus could open in the wrong place.

## 0.15.0 – 2027-01-01

- **Staying signed in works on more sites.** Besides cookies and local storage, the browser now keeps the small databases (IndexedDB) in which many web apps store a sign-in. Encrypted, and only for sites where you chose *Stay signed in here*.
- **Icons of websites** on tabs, bookmarks and the start page, made from pages you have open: an icon written into the page, or its logo. Nobody is asked for them. Many sites show their icon only when asked, so *Settings → Icons of websites* can let the browser ask the site you are on, or go back to letters.
- **Search in Settings.** Everyday settings come first, and the others wait under *Advanced settings*.
- **More** in the tools bar holds every tool that is not in the bar.
- **Keep it simple.** New users start with six tools: Find, Save, Translate, Summarize, Downloads and Ledger. The terminal and remote computers join with their first use, the others after three, and recording and torrents show their buttons once needed. If you already use the browser, your bar stays as it is; *Start again with six tools* is in the bar’s menu and in Settings.
- Inside: the interface is now a style sheet and 17 scripts instead of one file.

## 0.14.0 – 2027-01-01

Easier to use, with everything still there.

Bars and buttons
- **Names under the tools.** Right-click a bar to hide them, choose the tools, or move the bars and tabs. The two switches that took up room in the bars moved into this menu.
- **Tools you use join the bar.** Attach, Archive and Copying get a button after the third use. *Undo* is right there, and a tool you take out stays out.
- **One button to arrange tabs**, with a small picture of each layout.
- **The bookmark bar appears with your first bookmark.**
- **One meaning for each icon.** The house is the *Start page* and the heart is *My website* (they were Local home and Internet home). Four dots choose another AI. The gear is always Settings.
- **Erase everything** left the tools bar. It is in the app menu, in Settings, in ⌘K and under ⇧⌘⌫.
- Shortcuts show in tooltips and menus.

Help at the right moment
- The address bar offers **Translate** on a page in a language you do not read, **Archived copy** when an article asks for a subscription, and **Allow copying** when a site stops you. Pages that do not load offer an archived copy too. This is noticed on your Mac, and nothing is sent until you press.
- **Explain, Translate and Ask** appear next to text you select.
- **Short tips**, one at a time, when a feature first becomes useful. They replace the tour at the start, which is still in Settings.

The assistant
- **One box for everything.** “Make a picture of this page” or “Read this aloud” opens the right AI, filled in and with its cost. *Ask the chat instead* is one click away.
- **Suggestions fit the page**: a shop, an article, a form, a PDF, a video, a terminal or an empty tab.
- **Four AIs to choose from**: Automatic, Fast, Smartest and Private on this Mac. All the others are one click further. Those your privacy settings block stand apart, with the reason and a button to change it. Decision, Embeddings and Rerank are under *Advanced*.
- **Undo** a step the assistant took, or *Go back to before*. It covers typing, choices in lists, moving between pages, and opening or closing tabs. What was sent to a site stays sent.
- **Costs show when they matter**: for a task of 10 cents or more, near a limit, or when you point at the line under the chat.
- *Did this work?* is asked now and then, no longer after every task.

Tabs
- The tab menu has **Reload, Duplicate, Pin, Close other tabs and Reopen closed tab**. Closing several can be undone, and tabs you typed into stay open.
- **Point at a tab** to see a small picture of it.
- Removing a bookmark can be undone.

## 0.13.0 – 2027-01-01

The page you are on
- **Translate it in place** (⌃⌘L, or the button in the tools bar), into Arabic, English and seven other languages. The layout stays, Arabic runs from right to left, and *Show original* brings it back. You see what is sent and the highest cost first; what you typed into the page is left out.
- **Read an archived copy** (⌃⌘Y) opens the newest public copy from the Internet Archive. It asks the archive only when you press it.
- **Copy and right-click where a site forbids it**: *View → Allow Copying and Right-Click* for one site, or a setting for all.
- **Save pictures in full size**: the film button now also lists the largest pictures of a page and looks for the original behind a zoom viewer or a thumbnail.
- **Skip sponsors** in YouTube videos, with introductions and “like and subscribe”. Off until you turn it on in Settings. It asks SponsorBlock with four letters that many videos share, not with the video.
- **Load links ahead** when you point at them, within the same site. Off until you turn it on.
- Cookie banners from unknown makers are refused too, when they have a button that says so.

The assistant
- **Sources you can check.** A link in an answer opens the page and marks the words the claim rests on. Words that are in nothing the AI read are underlined in red.
- **PDFs and files.** The assistant reads a PDF that is open in a tab. Drop a PDF, Word file, text, table or picture on the window, or press the paper clip. It is read on this Mac, scans included, and sent only with your question.
- **A way out of errors**: try again, or with another AI that fits the task and your privacy settings.
- **Test the AIs you use** in Settings: one small task each, with the cost and a limit shown first.

Everyday use
- **Command palette** (⌘K): find a tab, bookmark, setting or action by name.
- **Unused tabs sleep** after 30 minutes, which frees memory, and load again when opened. Tabs that play something or hold typed text stay awake.
- **Staying signed in** now also keeps what a site stores in the browser besides cookies, encrypted.
- **Go back to the earlier version** in Settings, if an update disappoints.
- **Report a problem** in Settings writes a report without addresses or chats. You read it, and nothing is sent unless you send it.

Start page
- **News** now also comes from The World Now (news.sala.company). Reports of the same thing become one story with the plainest headline and the other outlets behind it. What many outlets report, and what is near you, comes first. Nearness goes by this Mac’s time zone and is worked out here.
- **Brief me** has an AI sum up the headlines, with links. The cost is shown first.
- **Arrange it**: drag cards, pin sites, and make shelves of your own.
- **Prayer times**, worked out on this Mac for the city of its time zone or one you choose.
- Backups include the start page.

## 0.12.0 – 2027-01-01

Added
- A personal start page, without an account: the sites you use most, news sorted by what you read about, your bookmarks, a note, and a directory of useful websites with the shelves you use first. Choose its parts, news topics and feeds of your own with the gear. It begins with the visits your bookmarks have counted.
- Two home buttons: the house opens your start page (*local home*, ⇧⌘H), the globe opens a website of your choice (*Internet home*, ⌃⌘H). A home page chosen earlier is now Internet home.

Privacy
- To know what you use, the browser counts site visits and words from page titles. They are encrypted on this Mac, never sent, and older use fades. Searches, pages opened *only once*, pages the AI opens and devices at home are left out; mail, bank, chat and health sites count as visits only. *Learn what I use* turns it off and forgets it; *Erase everything* clears it too.
- Headlines come straight from the publishers, without cookies, at most every half hour while you look at the page. Which ones are fetched depends only on the topics you choose, never on what you read. Each time is listed in the privacy ledger.

## 0.11.1 – 2027-01-01

Fixed
- Some models, such as DeepSeek R1, were offered but then refused with “No provider serves this model under your privacy settings”. Their zero-retention providers only allow chatting. They now answer as plain chat, with the same privacy, and a line says that they cannot see or use your pages. Pointing at such a model in the list says so too.
- While an answer is on its way, the panel shows which AI is thinking and for how long. Errors name the AI they came from.
- An address that does not exist now says so, instead of *This Connection Is Not Secure*.
- *Did this work?* is no longer asked when a model could not be reached, and that no longer counts against it.

## 0.11.0 – 2027-01-01

The page you are on
- Make a picture of it, have it read aloud, or make a song of it: two buttons at the top of those forms use the whole page or a summary. You see the text before it is sent, and personal details are left out.
- A recording or song can play by itself when it is ready, or be saved to a file.

Music
- A tab for AIs that make songs, which were among the chat models before. The price for each song is shown. The assistant can make songs too.

Reading aloud
- Recordings are MP3 files with every model. Where a model only gives plain sound, this Mac converts it.
- Long texts are read in parts and joined into one file.

Home page
- Choose your own in Settings, or right-click the house button. The address is encrypted.

Fixed
- The Window menu showed a single tab twice: once as the tab and once as its window. Windows are now listed only when there are several.

## 0.10.0 – 2027-01-01

Calmer pages
- Blocks ads before they load and closes the gaps they leave, with about 80,000 of EasyList's filters.
- Hides cookie banners. Those of well-known makers are also answered, always with no.
- Disguises this Mac: noise in what sites draw and play to recognize a computer, different for each site and session, and no screen size.
- Each of these can be turned off for one site with the shield in the address bar, or for all in Settings.

Floating video
- Float a video over other windows and keep browsing: the new button in the tools bar, or ⌥⌘P. Sending it back brings its tab to the front.

Changed
- Ad hosts moved from *Block trackers* to *Block ads*.

## 0.9.0 – 2027-01-01

Video and sound
- Save video, or only its sound, from a page: files, streams, and players that are fed in parts, which are saved as they play. The film button in the tools bar, or ⌥⌘S.
- Record a tab while it plays: only the video, the whole page, or only the sound. macOS asks for permission the first time.
- Streams that a site protects are refused.

Torrents
- Download magnet links and .torrent files. Click one, paste a magnet link in the address bar, or open a file from Downloads. The browser first says what it is and that others can see your IP address, and starts nothing before you agree.

Dangerous and fake sites
- Lists of dangerous sites, fake shops, and more ads and trackers, updated daily. Lists of gambling, adult and brand-new sites are optional, and you can add your own list or a hosts file.
- A page that says why a site was stopped, with ways back, on, or to the address you meant.
- Questions mistyped addresses, lookalike letters, well-known names in the wrong place, and unknown “banks” reached through a link.
- Shows where a short link goes before opening it.
- A caution before you type a password on a site you have never been to.
- Hides fake virus warnings, stops repeated pop-ups and message boxes, and refuses requests to send notifications.
- Warns about downloads that are programs made to look like documents. macOS now checks downloaded programs before they first open.
- Websites can no longer reach devices on your home network.
- The assistant cannot open, read or use a dangerous site, even one you opened yourself.

## 0.8.0 – 2027-01-01

Assistant
- Forms show the expected cost before you press the button.
- A monthly spending limit for everything, next to the one per task.
- The assistant makes pictures, speech and video itself when asked, after showing the cost.
- Send a result or an answer to another AI.
- Ask two or three AIs the same question and compare the answers side by side.
- A microphone button for dictation, and recording in transcription forms.
- Select text on a page to explain, translate or rewrite it, or to ask about it.
- AIs that run on this Mac, through Ollama or LM Studio. Nothing leaves the Mac.
- Chats can be kept, encrypted. Off by default.

Browser
- More than one window.
- Groups of tabs. The assistant’s tabs get their own.
- Bookmark folders, and dragging to reorder.
- Import bookmarks from Safari, Chrome, Opera, Firefox and others on this Mac, and export them.
- A list of downloads with progress, cancel and Show in Finder.
- A backup of bookmarks and settings, encrypted with a password, for another Mac.
- A short tour, once.

## 0.7.0 – 2027-01-01

- AI models that do other things than chat: images, video, speech, transcription, decisions, embeddings and rerank. Each has a form with the fields that model takes, and its result appears in the assistant panel, where you can play, save or edit it.
- Tabs at the top of the model list choose the kind of AI.
- A home button in the assistant panel goes back to choosing the kind of AI.
- An AI bar at the top of the assistant panel shows the AIs you used last. One click switches; the star keeps one there.
- A specialized model that may keep what you send is used only after you allow it, one request at a time.

## 0.6.1 – 2027-01-01

- The model list is much shorter: one line for each maker, with its models side by side under short names. Point at a model to see its full name, what it is good for, its price and whether it keeps data.

## 0.6.0 – 2027-01-01

- The browser updates itself. The update button and menu download the new version, check the developer’s signature, and install it when you press Restart now. Before this, they only opened the download page.
- Tabs are now along the bottom of the window. A button in the tools bar, and Settings, move them between bottom and top.
- Up to four tabs on screen at once. Five buttons at the end of the tab bar choose one tab, a grid, side by side, stacked, or one large with three above it. Click in a page to use it.
- A home button beside the address bar, also ⇧⌘H, and the reload button is now next to it.
- A second button moves the tools bar between left and right.

## 0.5.2 – 2027-01-01

- Terminal tabs use the font, colours and cursor of your default profile in the Mac’s Terminal app, so prompt symbols show as they do there.
- Remote computers looks for computers by itself when opened, and can scan every address on your network to find PCs that do not announce themselves.

## 0.5.1 – 2027-01-01

- The Kuwait Cocktail menu has Check for Updates.

## 0.5.0 – 2027-01-01

- A new look: every icon is a real 3D object in colour, and buttons and switches look like things you can press. The tools bar icons are twice as big.
- Tabs are raised and cast a shadow; the selected one stands higher, with a bigger shadow.
- Web pages, the terminal, the address bar and the other main text fields look sunk into the window.
- The assistant floats above the window, with a soft shadow around it.

## 0.4.0 – 2027-01-01

- The assistant answers in the chat. It looks things up out of sight, signed out, and leaves your tabs alone; links are there if you want to dig deeper. It no longer asks before reading such public pages; Settings can turn the question back on.
- A new message is no longer held up by an unanswered card, and messages sent while a task runs are never lost.
- Emails, phone numbers, ID numbers, cards and bank accounts on pages are hidden before anything is sent, and covered in screenshots. The AI can use them without seeing them.
- On bank and email sites the AI asks before every action, even with full control.
- Long tasks start with a short plan you can approve or change.
- Below the chat: cost of this task, spent this month, and money left.
- The browser counts how well each model does for you and suggests a better one.
- New: terminal tabs (⌥⌘T), which the assistant can help with. Every command that could change something is shown to you first.
- New: remote computers (⌥⌘R), to open a terminal on other Macs and PCs, or see a Mac’s screen with Screen Sharing.
- The magnifying glass also searches the privacy ledger, including what was sent, and settings.
- The Window menu lists only the tabs that are really open.

## 0.3.4 – 2027-01-01

- The sidebar button is now an Assistant button that also shows which AI model is in use.

## 0.3.3 – 2027-01-01

- The update button is now at the end of the tools bar. It moves to the top toolbar if the tools bar is hidden.
- Fixed: the "Save key" button could not be read.

## 0.3.2 – 2027-01-01

- Fixed: the OpenRouter key field, and the reply field when the AI asks a question, ignored typing and pasting.

## 0.3.1 – 2027-01-01

- An update button in the toolbar lights up when there is a newer version, and opens the download page. The browser now asks GitHub once a day; each check is in the privacy ledger, and Settings can turn it off.
- The installer can be downloaded from GitHub.

## 0.3.0 – 2027-01-01

- Fixed: a page could show another site's address in the address bar while that site was still loading. AI consent now also follows the page really on screen.
- Fixed: screenshots for the AI included frames from sites you had not agreed to share. They are now covered.
- Spending limit per task, $1 by default. Prompt caching for Claude models.
- Tracker blocking now uses EasyList and EasyPrivacy: more than 60,000 hosts instead of about 110.
- Stay signed in on sites you choose, encrypted.
- One question per task for pages the AI opens in new, signed-out tabs.
- Address bar suggestions from bookmarks and open tabs.
- Reopen tabs after quitting. Optional, encrypted.
- Check for updates from Settings.
- Bookmark bar under the address bar and a tools bar on the left. Drag either to any side, or hide it.
- Tabs are easier to tell apart: site colours, a clear active tab, and the site name when titles match.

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
