# Every Pocket app

There are <!-- gen:app-count -->104<!-- /gen:app-count --> Pocket apps besides Core. <!-- gen:catalog-count -->103<!-- /gen:catalog-count --> of them are in the signed
[app catalog](installer.md#the-app-catalog), so Core can install them. Pocket Box
ships <!-- gen:box-count -->101<!-- /gen:box-count -->.

**Tier.** *Flagship* apps (<!-- gen:flagship-count -->20<!-- /gen:flagship-count -->) are the daily drivers a full Pocket Box installs
when nobody picks. *Optional* apps are one click away in Core → Install an app.
*Not on the box* apps install from the catalog only.

**AI tools** counts the tools an assistant can call in the app through Core's MCP
gateway ([docs/mcp-apps.md](mcp-apps.md)); – means none yet.

This page is generated. `python3 scripts/gen-docs.py` rewrites it from
`docs/catalog-snapshot.json` and Core's MCP catalog; `--refresh` fetches the
catalog and Pocket Box's bundles first. Edit the text outside the marked parts only.

## Bundles

Pocket Box installs these groups (`pocket-install --bundle office,media`). An app
can be in more than one.

<!-- gen:bundles-table -->
| Bundle | Apps |
|---|---|
| **Flagship** (a full box when nobody picks) | Hub, AI, Notes, Tasks, Calendar, Contacts, Files, Documents, Photos, Mail, Money, Vault, Search, Day, Alerts, Backups, Habits, Health, Watch, Music |
| Lite (Pocket Box Lite) | AI, Alerts, Backups |
| Essentials | Notes, Tasks, Calendar, Contacts, Files, Photos, Search, Hub, Day, Vault, Move |
| Office | Office, Documents, Mail, Calendar, Contacts, Tasks, Notes, Files, Sign, Invoicing, Tables, Forms, Time, Boards, Draw, Slides, Whiteboard, Booking, Math |
| Developer | Projects, Review, PR Review, Blueprint, Errors, Monitoring, Database, Network, Remote, Flows, Lookout, Notes, Draw, Time, Whiteboard, Vault, Print Farm |
| Media | Photos, Watch, Music, Audiobooks, Podcasts, Radio, Library, Bookshelf, Reader, Requests, Subtitles, Games, Karaoke, Jam, Photo Lab, Game Builder, Puzzlecraft, Quest |
| Home & family | Family, Calendar, Tasks, Kitchen, Chat, Split, Home, Pets, Wishlist, Parcels, Renewals, Photos, Capsule, Forum, Rooms, Cameras, Devices |
| Money | Money, Wealth, Invoicing, Split, Wallet, Renewals, Garage, Rentals, Inventory, Parcels |
| Health & outdoors | Health, Fitness, Nutrition, Habits, Still, Trails, Weather, Places, Travel, Map, Movement, Sky |
<!-- /gen:bundles-table -->

## The apps

<!-- gen:apps-table -->
### Platform

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| [AI](https://pockethomelab.com/apps/ai/) | Claude Code and Codex on your own server, from any browser or phone, with approvals and scheduled checks. | Flagship | – | 5 |
| [Alerts](https://pockethomelab.com/apps/alerts/) | One inbox for every alert your server and apps send, with only what matters reaching your phone. | Flagship | – | – |
| [Flows](https://pockethomelab.com/apps/flows/) | Automations for your server: when something happens, Flows sends a push, adds a task or calls a web address. | Optional | Developer | – |
| [Hub](https://pockethomelab.com/apps/hub/) | A personal home page for your box: your apps, today's tasks and meals, quick capture and widgets in one place. | Flagship | Essentials | 2 |
| [Move](https://pockethomelab.com/apps/move/) | Moving in and out of your Pocket apps: Google Takeout, Evernote, Notion, iCloud in; one archive of open files out. | Optional | Essentials | – |
| [Search](https://pockethomelab.com/apps/search/) | Private web search through your own server, with your Pocket apps in the same results. | Flagship | Essentials | 2 |
| [Vault](https://pockethomelab.com/apps/vault/) | Your passwords, cards, notes and identities on your own server, in the official Bitwarden apps, encrypted on your devices so the server never sees a password. | Flagship | Essentials, Developer | 1 |

### Organise

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| [Blog](https://pockethomelab.com/apps/blog/) | Your own blog without any programming: pick a look, write in an editor that shows the post as it will read, and publish to fast pages with no trackers. | Optional | – | 15 |
| [Boards](https://pockethomelab.com/apps/boards/) | Trello-style boards, lists and cards for plans, chores and projects, on your own or shared with your household. | Optional | Office | – |
| [Calendar](https://pockethomelab.com/apps/calendar/) | A shared calendar for the household that syncs to every phone and pulls in iCloud, Google and Nextcloud. | Flagship | Essentials, Office, Home & family | 6 |
| [Chat](https://pockethomelab.com/apps/chat/) | Private chat for your household and friends on your own server: groups, polls, shared to-do lists and cards from your apps, with a catch-up only you see. | Optional | Home & family | 8 |
| [Clips](https://pockethomelab.com/apps/clips/) | Clipboard history, text snippets and search shortcuts on your own server, searchable from every device. | Optional | – | 5 |
| [Contacts](https://pockethomelab.com/apps/contacts/) | Everyone you know in one searchable place, synced to every phone over CardDAV. | Flagship | Essentials, Office | 5 |
| [Documents](https://pockethomelab.com/apps/documents/) | Scans and paper files made searchable, tagged and filed for you. | Flagship | Office | 6 |
| [Draw](https://pockethomelab.com/apps/draw/) | Sketches, text diagrams and detailed diagrams in one place, with history and search. | Optional | Office, Developer | – |
| [Files](https://pockethomelab.com/apps/files/) | Your files on your own server, with private folders, shares, a WebDAV drive and encrypted links that expire. | Flagship | Essentials, Office | 8 |
| [Forum](https://pockethomelab.com/apps/forum/) | Forums for your family, club, team or community: topics and replies, questions with an accepted answer, events with who is coming, private or public… | Optional | Home & family | 13 |
| [Mail](https://pockethomelab.com/apps/mail/) | All your email accounts in one calm inbox, with fast search, snooze, send later and undo send. | Flagship | Office | – |
| [Notes](https://pockethomelab.com/apps/notes/) | Markdown notes kept as plain files where you choose, with search, backlinks, tasks and history. | Flagship | Essentials, Office, Developer | 7 |
| [Office](https://pockethomelab.com/apps/office/) | Open and edit Word, Excel and PowerPoint files in the browser, wherever they are stored. | Optional | Office | 6 |
| [Sign](https://pockethomelab.com/apps/sign/) | E-signatures on your own server: send a PDF to sign from any phone without an account, or sign one yourself, and get back a sealed PDF with who signed when. | Optional | Office | 13 |
| [Slides](https://pockethomelab.com/apps/slides/) | Make and give presentations from your own server: reusable layouts and themes, speaker notes, a presenter screen on your phone… | Optional | Office | 11 |
| [Tasks](https://pockethomelab.com/apps/tasks/) | Tasks with areas, lists and smart views, synced to Apple Reminders and other apps over CalDAV. | Flagship | Essentials, Office, Home & family | 8 |
| [Voice](https://pockethomelab.com/apps/voice/) | Voice memos written out on your own server, tidied up by AI, with the tasks, appointments and spending you mentioned one tap from your other apps. | Optional | – | 10 |

### Life

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| [Capsule](https://pockethomelab.com/apps/capsule/) | Time capsules you keep yourself: letters, photos, recordings and guesses sealed until a day you choose, hidden from everyone, you included, until it opens. | Optional | Home & family | 10 |
| [Day](https://pockethomelab.com/apps/day/) | A journal that fills itself in from the other apps on your server, with room for your own words. | Flagship | Essentials | 5 |
| [Family](https://pockethomelab.com/apps/family/) | The whole household in one place: who picks up the children today, the family's week, chores in turns with stars… | Optional | Home & family | 24 |
| [Fitness](https://pockethomelab.com/apps/fitness/) | Your training log: workouts set by set with a rest timer, routines on a weekly plan, personal records and progress per exercise and muscle. | Optional | Health & outdoors | 12 |
| [Habits](https://pockethomelab.com/apps/habits/) | A habit tracker based on the one-page bullet-journal spread: a month grid, a few scores and one good thing a day. | Flagship | Health & outdoors | 5 |
| [Health](https://pockethomelab.com/apps/health/) | Everything your iPhone and watch record about your health, kept on your own server with goals and trends. | Flagship | Health & outdoors | – |
| [Horoscope](https://pockethomelab.com/apps/horoscope/) | Birth charts, a daily horoscope and compatibility, worked out from where the planets really are. | Optional | – | – |
| [Kitchen](https://pockethomelab.com/apps/kitchen/) | Recipes, a weekly meal plan, the shopping list and the pantry in one place on your own server. | Optional | Home & family | 9 |
| [League](https://pockethomelab.com/apps/league/) | Sport with friends: a group for each sport you play, the next game planned or voted on, who's in with a waiting list, fair teams… | Optional | – | 16 |
| [Learn](https://pockethomelab.com/apps/learn/) | Flashcards with spaced repetition that show each card just before you would forget it. | Optional | – | – |
| [Map](https://pockethomelab.com/apps/map/) | Everything with a place on one map: where you went, your places, trails, trips, photos and payments from your other Pocket apps, each a layer… | Optional | Health & outdoors | 9 |
| [Math](https://pockethomelab.com/apps/math/) | Sums written the way you think them, with units, money, percentages and dates, plus graphs, geometry, data, ready calculations for home and money… | Optional | Office | 14 |
| [Movement](https://pockethomelab.com/apps/movement/) | Your location history kept at home: where you went, how and how far, and the countries you have visited. | Optional | Health & outdoors | 13 |
| [Nutrition](https://pockethomelab.com/apps/nutrition/) | Your food diary: meals with calories, protein, carbs and fat, water, goals worked out for you, barcodes and a meal described in a sentence. | Optional | Health & outdoors | 9 |
| [Pets](https://pockethomelab.com/apps/pets/) | Look after your pets: each one's papers, vet and food, care that comes back with a reminder, a health log with what it cost, and weight over time. | Optional | Home & family | 18 |
| [Places](https://pockethomelab.com/apps/places/) | The places you love and the ones you want to try: restaurants, cafés, bars, museums and viewpoints on a list and a map, with every visit and what it cost. | Optional | Health & outdoors | 19 |
| [Sky](https://pockethomelab.com/apps/sky/) | Your night sky: whether tonight will be clear and dark, what is up and when, a star map that follows your phone, satellites, comets and eclipses… | Optional | Health & outdoors | – |
| [Still](https://pockethomelab.com/apps/still/) | Guided breathing and meditation on your own server, with a journal that shows what actually calms you. | Optional | Health & outdoors | – |
| [Trails](https://pockethomelab.com/apps/trails/) | Plan hikes, walks, runs and rides: routes on a topographic map with the climb and the time, the weather on the day, what to pack… | Optional | Health & outdoors | 13 |
| [Translate](https://pockethomelab.com/apps/translate/) | Translate text, photos, documents and conversations on your own server, with Pocket AI or an offline engine, and keep a phrasebook, a glossary and your history. | Optional | – | – |
| [Travel](https://pockethomelab.com/apps/travel/) | Plan a trip, track what it really costs, and see where you went and what you photographed, on one page. | Optional | Health & outdoors | 7 |
| [Wardrobe](https://pockethomelab.com/apps/wardrobe/) | Your clothes in one place: what goes with what for your style, today's outfit for the weather and your calendar, the laundry, packing, and what is worth buying. | Optional | – | 15 |
| [Weather](https://pockethomelab.com/apps/weather/) | The weather for your places: now, 48 hours and ten days, air and pollen, warnings with your own limits, advice for your plans and a diary of every day. | Optional | Health & outdoors | 7 |

### Money

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| [Garage](https://pockethomelab.com/apps/garage/) | Every vehicle on one page: fuel economy, service history, running costs, reminders and documents. | Optional | Money | 11 |
| [Home](https://pockethomelab.com/apps/home/) | Look after your home: appliances, upkeep that reminds you before it is due, repairs and what they cost, and meter readings. | Optional | Home & family | 24 |
| [Inventory](https://pockethomelab.com/apps/inventory/) | A home inventory for the household: what you own, how many, where it is and whose it is. | Optional | Money | 6 |
| [Invoicing](https://pockethomelab.com/apps/invoicing/) | Invoices, time tracking and payments for freelancers and one-person businesses, on your own server. | Optional | Office, Money | 6 |
| [Money](https://pockethomelab.com/apps/money/) | Personal finance on your own server: quick entry, any currency, bills, budgets and what is safe to spend. | Flagship | Money | 8 |
| [Parcels](https://pockethomelab.com/apps/parcels/) | Every parcel in one place: where it is, when it arrives, a push when it is out for delivery, and the last day to send it back. | Optional | Home & family, Money | 12 |
| [Renewals](https://pockethomelab.com/apps/renewals/) | Everything that runs out, in one list: passports, ID cards, insurance, the car's papers, warranties, domains and subscriptions, each with a reminder in time. | Optional | Home & family, Money | 10 |
| [Rentals](https://pockethomelab.com/apps/rentals/) | The homes you rent out in one place: places and units, tenants and leases, rent due, paid and late, deposits, repairs and inspections… | Optional | Money | 14 |
| [Rooms](https://pockethomelab.com/apps/rooms/) | Plan your home to scale: rooms, doors, windows and your own furniture by its real size, layouts side by side and in 3D… | Optional | Home & family | 13 |
| [Split](https://pockethomelab.com/apps/split/) | Split costs for trips, flat shares and dinners: who paid what, in any currency, and who owes whom. | Optional | Home & family, Money | 6 |
| [Wallet](https://pockethomelab.com/apps/wallet/) | Loyalty cards, gift cards, tickets, boarding passes and ID papers on your own server, ready to scan at the till or the gate. | Optional | Money | 12 |
| [Wealth](https://pockethomelab.com/apps/wealth/) | Everything you own and owe in one number: accounts, investments with live prices, pension, the flat and the car, minus the mortgage and loans, and how it moves. | Optional | Money | 13 |
| [Wishlist](https://pockethomelab.com/apps/wishlist/) | Wishlists and gift ideas that watch prices and stop the family buying the same present twice. | Optional | Home & family | – |

### Work

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| [Blueprint](https://pockethomelab.com/apps/blueprint/) | See how any codebase is built: its structure, who uses what, and every endpoint, table and setting. | Optional | Developer | – |
| [Booking](https://pockethomelab.com/apps/booking/) | Booking pages people use to pick a free time with you, without an account and without emails back and forth: your hours and your calendar decide what is free. | Optional | Office | 16 |
| [CRM](https://pockethomelab.com/apps/crm/) | Your possible work from the first talk to signed: deals on a board by stage, what each is worth, always a next step… | Optional | – | 12 |
| [Database](https://pockethomelab.com/apps/database/) | Browse, query and safely edit every PostgreSQL, MySQL, Redis and SQLite database on your server. | Optional | Developer | – |
| [Forms](https://pockethomelab.com/apps/forms/) | Forms and surveys anyone can fill in without an account, with one inbox for the answers and one click to turn an answer into a contact, a project… | Optional | Office | 12 |
| [Jobs](https://pockethomelab.com/apps/jobs/) | Your job search in one place: jobs on a board from saved to hired, postings read from a link, interviews in your calendar… | Optional | – | 14 |
| [PR Review](https://pockethomelab.com/apps/pr-review/) | Read a pull request as a story, in the order the change makes sense, with one sentence per file. | Optional | Developer | 9 |
| [Print Farm](https://pockethomelab.com/apps/printfarm/) | Your 3D printers in one place: what each is printing and when it is done, a queue, models in 3D, spools with what is left, and what every print cost. | Optional | Developer | 17 |
| [Projects](https://pockethomelab.com/apps/projects/) | Linear-style issues, boards, projects and roadmaps for a household or a small team. | Optional | Developer | 27 |
| [Review](https://pockethomelab.com/apps/review/) | Review a PDF together with pinned comments, tracked issues, a strict sign-off and a report of who read what. | Optional | Developer | 8 |
| [Tables](https://pockethomelab.com/apps/tables/) | Your own small databases without code, like Airtable on your own server. | Optional | Office | 10 |
| [Time](https://pockethomelab.com/apps/time/) | One timer for everything you do, shared by your Pocket apps, with your whole week in one list. | Optional | Office, Developer | – |
| [Whiteboard](https://pockethomelab.com/apps/whiteboard/) | A whiteboard without edges for thinking together: sticky notes, shapes, arrows, frames and drawings, with everyone's changes live, dot votes… | Optional | Office, Developer | – |

### Media

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| [Audiobooks](https://pockethomelab.com/apps/audiobooks/) | An audiobook library and player for the household, with chapters, bookmarks and your place kept everywhere. | Optional | Media | – |
| [Bookshelf](https://pockethomelab.com/apps/bookshelf/) | A private reading log: what you read, what you thought of it, the lines worth keeping and what to read next. | Optional | Media | 6 |
| [Game Builder](https://pockethomelab.com/apps/gamebuilder/) | Make small games without code: draw levels on a grid, give things looks and behaviours, write rules as sentences, then share a link anyone can play. | Optional | Media | 12 |
| [Games](https://pockethomelab.com/apps/games/) | Your retro game library: play in the browser, saves that follow you, and RomM apps on your handheld. | Optional | Media | – |
| [Guitar](https://pockethomelab.com/apps/guitar/) | Your guitar tabs and your practice in one place, with playback, loops, a speed trainer and a practice log. | Optional | – | – |
| [Jam](https://pockethomelab.com/apps/jam/) | Record music one layer at a time: a guitar, then the bass over it on headphones, then the voice, all lined up, every take kept, mixed down to one file. | Optional | Media | – |
| [Karaoke](https://pockethomelab.com/apps/karaoke/) | Karaoke at home: songs from your files, YouTube or Pocket Music with the words lighting up, in any key, and nights where guests pick songs on their phones. | Optional | Media | 14 |
| [Library](https://pockethomelab.com/apps/library/) | Every ebook, comic and manga you own in one place, with a browser reader and your place synced to KOReader. | Optional | Media | – |
| [Music](https://pockethomelab.com/apps/music/) | Your music server and player for the whole household with its own built-in library — no Navidrome required, with daily mixes, synced lyrics and Subsonic apps. | Flagship | Media | – |
| [Photo Lab](https://pockethomelab.com/apps/photolab/) | A picture editor on your own server: crop, fix the light and colour, add text, blur faces, remove backgrounds and save a copy, with the original never changed. | Optional | Media | 7 |
| [Photos](https://pockethomelab.com/apps/photos/) | Your household's photos in one calm, private app with its own built-in library — no Immich required, and switchable anytime. | Flagship | Essentials, Media, Home & family | 3 |
| [Podcasts](https://pockethomelab.com/apps/podcasts/) | A podcast server that also turns YouTube channels into podcasts, with your place kept on every device. | Optional | Media | 8 |
| [Puzzlecraft](https://pockethomelab.com/apps/puzzlecraft/) | Make crosswords, sudoku, word searches, quizzes and more, each checked for one fair answer, then print them or share a link. | Optional | Media | 15 |
| [Quest](https://pockethomelab.com/apps/quest/) | Run your fifth-edition tabletop games: character sheets built by the rules, campaigns with game nights, fights with an initiative tracker… | Optional | Media | – |
| [Radio](https://pockethomelab.com/apps/radio/) | Internet radio from around the world, plus radio channels made from your own music library. | Optional | Media | – |
| [Reader](https://pockethomelab.com/apps/reader/) | Your feeds and read-later list in one calm place, with highlights, search and sync to your phone's RSS app. | Optional | Media | – |
| [Requests](https://pockethomelab.com/apps/requests/) | Ask for a film, a show or an album and follow it until it is ready to watch or listen to. | Optional | Media | – |
| [Sphere](https://pockethomelab.com/apps/sphere/) | Your video library with a VR player in the browser, previews, lookups that name your files, and downloads from a link. | Optional | – | – |
| [Subtitles](https://pockethomelab.com/apps/subtitles/) | Keeps your library's subtitles in sync with the audio, automatically, without ever making a file worse. | Optional | Media | 6 |
| [Watch](https://pockethomelab.com/apps/watch/) | Films and shows for the whole household with its own built-in media server — no Jellyfin required, plus history, watchlist and requests. | Flagship | Media | – |

### Server

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| [Backups](https://pockethomelab.com/apps/backups/) | Back up the whole server, copy it off-site, and get a plain answer to whether everything is safe. | Flagship | – | 2 |
| [Cameras](https://pockethomelab.com/apps/cameras/) | Your security cameras on your own server: every camera live, what they saw in one sentence from AI, recordings by day… | Optional | Home & family | 13 |
| [Devices](https://pockethomelab.com/apps/devices/) | Self-hosted home for your own hardware: add a device, connect it with a token and change its settings from a web UI. | Optional | Home & family | – |
| [Errors](https://pockethomelab.com/apps/errors/) | Error tracking for your apps and websites on your own server: what broke, where in the code, how often and since which release. | Optional | Developer | 16 |
| [Lookout](https://pockethomelab.com/apps/lookout/) | Watches web pages for you and says, in one sentence, what changed and whether it matters. | Optional | Developer | – |
| [Monitoring](https://pockethomelab.com/apps/monitoring/) | Watch your server and other machines live, with a year of history and phone alerts when something goes wrong. | Optional | Developer | 4 |
| [Network](https://pockethomelab.com/apps/network/) | Every device on your home network in one readable list, with alerts when something new joins. | Optional | Developer | – |
| [Remote](https://pockethomelab.com/apps/remote/) | Your own computers from a phone or a browser: a Mac, a Windows PC or a Linux terminal over your tailnet, with Wake-on-LAN… | Optional | Developer | – |

### Other

| App | What it does | Tier | Bundles | AI tools |
|---|---|---|---|--:|
| Analytics | Self-hosted website analytics without cookies (a Google Analytics / Plausible alternative). | Not on the box | – | 27 |
| Insights | Self-hosted cross-app analysis for the Pocket apps: reads Garage and Money through Pocket Core links… | Not on the box | – | 2 |
| Sketch | Self-hosted 2D/3D room, kitchen and cabinet planner: interactive 2D floorplan with magnetic snapping, 4-wall elevations, realistic WebGL 3D Studio… | Not on the box | – | – |
<!-- /gen:apps-table -->
