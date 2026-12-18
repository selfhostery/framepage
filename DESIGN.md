# Framepage design

> **Status: approved on 2026-12-01** (the palette, Noto Sans, the rules below). This file is the design system of the web app: what every screen follows. An agent reads it before building or changing any screen, together with the `frontend-design` skill. A change of look starts here, not in a component.

## The brief

- **What Framepage is:** a self-hosted place to keep the movies you want to see and the ones you have seen (series and books later), shared by a household or a small group of friends on one server.
- **The one job of every screen:** help a person decide what to watch next, and record what they watched, in a few taps.
- **Who:** movie lovers, on a phone on the sofa as often as on a laptop. Not film critics, not admins (the admin screens follow the same system, quieter).
- **Mood:** a small private screening room. Dark and calm, the posters and stills are the color; the interface steps back. Warm golden light (the logo's amber) marks what you can act on and what is yours.
- **Never:** a dashboard look, neon gradients, glassmorphism, emoji as icons, cards inside cards inside cards, every block with the same border and radius.

## Principles

1. **Pictures first.** Posters, backdrops and faces carry the page. Text sits on calm surfaces next to them, not on top of busy images (except the hero, over a darkened backdrop).
2. **One accent, used for meaning.** Amber is for the primary action, the current selection, the user's own things (my rating, "this movie") and, in the dark theme, focus. Not for decoration, not for links in running text.
3. **Hierarchy by size, weight and color before boxes.** A section is a heading and space, not a bordered card, unless it is an object you act on (a card, a dialog, a tile). Labels are smaller and muted; values are the ink.
4. **Content sizes the box.** No card stretches to fill a column; side columns are as tall as their content and may stick while the page scrolls.
5. **Same thing, same look.** A poster, a person, a status, a rating look the same on every screen (the components below).
6. **Every device is first-class.** Designed at phone, tablet and desktop widths at once (size classes below); touch targets at least 44 px; nothing scrolls sideways except the rows meant to.

## Size classes and layout

Material 3's window size classes, by the width of the viewport:

| Class | Width | Layout |
|---|---|---|
| **compact** | < 600 px | one column; navigation in a bottom bar; dialogs become bottom sheets; rows of cards scroll sideways with snap |
| **medium** | 600–1023 px | one column, wider cards; navigation as an icon rail |
| **expanded** | ≥ 1024 px | navigation as a sidebar; main column + a side rail where a page has one (the movie page's Mine, ratings and facts); grids get more columns |

- Page width: content max 1200 px, centered; side gutter `clamp(16px, 4vw, 32px)` plus the safe-area insets.
- Components adapt to **their container** (Tailwind 4 container queries `@container`, `@sm:`…), pages to the size class. A poster grid is `repeat(auto-fill, minmax(var(--poster-min), 1fr))`.
- Vertical rhythm: sections 32–48 px apart (fluid), inside a section 12–16 px.

## Tokens

Defined once in `web/src/index.css` (`:root` for light, the dark blocks for dark, `@theme inline` maps them to Tailwind). Components use tokens only, never raw colors. In the code `ink` is `text` (`text-text`), and `accent-text` is the accent for text. The primary fill is the token `primary`: amber with navy text in the dark theme, but navy with white text in the light theme (as the app has it today); `amber` is the brand amber in both themes. Whether light-theme primary buttons turn amber is decided with the screens that use them, not by this foundation.

### Color

Dark is the primary theme; light is designed with the same care (not an inversion). The logo's two colors are the brand: deep navy and golden amber.

| Token | Role | Dark | Light |
|---|---|---|---|
| `bg` | page | #06111F | #F3F6FA |
| `surface` | sections that need a ground, cards | #0C1D33 | #FFFFFF |
| `raised` | things on a surface: chips, inputs, hover | #12284A | #EEF2F8 |
| `overlay` | dialogs, sheets, menus | #102540 | #FFFFFF |
| `line` | hairlines, dividers | #1C3150 | #DBE2EC |
| `ink` | text | #E8EEF6 | #0B1B30 |
| `muted` | secondary text, labels | #8FA0B6 | #546378 |
| `accent` | primary action, selection, "mine" | #FFB91F | #8A5800 (text) / #FFB91F (fills) |
| `focus` | the keyboard focus ring (`:focus-visible`): 2 px outline, 2 px offset; text fields show it as border and halo | #FFB91F | #071A33 |
| `accent-ink` | text on accent | #071A33 | #071A33 |
| `status-plan` / `-done` / `-drop` | library statuses | #8FA6FF / #6BD68F / #FF8A98 | #3F63D8 / #2D8A4E / #C23B4E |
| `status-watch` / `-pause` | the series' statuses *Watching* and *Paused*; watching also fills progress bars | #5FD3DC / #C3B2F0 | #0E7C86 / #6B55A8 |
| `danger` | destructive actions | #FF8A98 | #C23B4E |

Focus: one ring for every control, set once in `index.css` (`:focus-visible`) and the `focus` token; components do not choose their own colour for it. It is at least 3:1 to the ground (WCAG 2.2): amber on the dark grounds, navy on the light ones (amber on white would not be). On a ground that is navy in both themes (the movie hero, the franchise header) the token is amber again: `[--focus:var(--amber)]` on that block.

Contrast: body text ≥ 4.5:1 on its ground, large text and icons ≥ 3:1, in both themes. Status colors are never the only signal (a word or an icon goes with them).

### Type

- **One family for everything: Noto Sans** (variable, self-hosted from npm, `@fontsource-variable/noto-sans`; decision of 2026-12-01). It has the widest language coverage of the candidates compared (Latin with its extensions, Cyrillic, Greek, Vietnamese, Devanagari), and the Noto family has a sibling in the same style for almost every other script. Character comes from size, weight and tight tracking in headings, not from a second display face.
- **Other scripts fall back to the device's own fonts** named in the stack after Noto Sans (Noto Sans CJK and the Noto script fonts where installed, then Hiragino, Yu Gothic, Microsoft YaHei, Malgun Gothic, …). They are not bundled: the CJK fonts alone would add tens of megabytes to the server binary, which embeds the web app. Needed today already: original titles come from TMDB as they are (千と千尋の神隠し). A language of the interface in such a script would bundle its Noto sibling then.
- Numbers in rows and tables use tabular figures.
- **Fluid scale** (Utopia, 360 px → 1280 px, ratio 1.2 → 1.25):

| Step | Use | Size |
|---|---|---|
| `xs` | captions, labels | 12 → 12 px |
| `sm` | secondary text, card lines | 13 → 14 px |
| `base` | body | 15 → 16 px |
| `lg` | section headings | 18 → 20 px |
| `xl` | page headings | 22 → 28 px |
| `2xl` | the hero's title | 28 → 44 px |
| `num` | big figures (ratings, money) | 20 → 24 px |

- Running text at most ~65 characters wide; headings `text-wrap: balance`; uppercase only for tiny labels, with letter-spacing.

### Space, radius, elevation, motion

- **Space:** 4 px base (Tailwind's scale); section gaps fluid (`clamp`).
- **Radius:** 6 px chips and badges, 10 px posters and photos, 16 px cards and sheets, full for pills and avatars.
- **Elevation:** in the dark theme by lighter grounds (`surface` → `raised` → `overlay`), not shadows; a soft shadow only for overlays (menus, dialogs). In light, a hairline or a light shadow.
- **Motion:** 150–250 ms, ease-out; only to show where something came from or went (a sheet sliding up, a tab underline moving). Nothing moves for `prefers-reduced-motion`.
- **Images:** posters and person photos 2:3, backdrops 16:9; always from our image cache; a calm placeholder (initials or a gradient from the navy) while missing.

## Components

Built on **shadcn/ui** (Radix underneath, code in `web/src/components/ui`), restyled with the tokens; icons from **Lucide** (stroke 1.75, 20 px default). **Servers:** media servers (Plex and the like: the Settings menu item, the Home step, server chips, the unmatched-files page) are always Lucide `Server` (Android: `Dns`); the Framepage server itself (the administrator's *Server* item) is `ServerCog` (Android: `DisplaySettings`), so the two are never confused. A component is added to `ui/` only when a screen needs it.

| Component | Rule |
|---|---|
| Button | primary (amber fill), secondary (raised), ghost, danger; 44 px tall on touch; one primary per view. **States:** hover and pressed (active) are visible on every ground (`bg`, `surface`, `raised`) in both themes: ghost and secondary are tinted with the `ink` colour (10 % / 20 % on ghost and 12 % / 22 % on secondary; a ghost with coloured text, such as danger, takes the lighter `SOFT_TINT` (`lib/buttonTint.ts`) of 5 % / 7 % so the text keeps 4.5:1 on it; the ghost's hairline gets stronger and it shrinks 2 % when pressed. The status trigger has no tint: its coloured text and hint must keep 4.5:1, so hover makes the border full-colour and pressing shrinks it and adds a 2 px ring, which stays under reduced motion), never with a ground token (a ghost on a `surface` card must not hover to `surface`); primary and danger get brighter on hover and darker when pressed; the pointer is a hand; disabled has no hover, no hand and 60 % opacity; the change takes 150 ms and is instant for `prefers-reduced-motion` |
| Input, select, combobox | `raised` ground, 44 px, label above, error under it |
| Tabs | text tabs with an amber underline (sections); segmented control for 2–3 view switches |
| Dialog / Sheet | a dialog on expanded, a bottom sheet on compact; closing it (also by a save) gives the keyboard focus back to what opened it, or to the control that took its place |
| Menu, tooltip, toast | shadcn defaults restyled; toasts bottom-center on compact |
| **ⓘ with a note** | `components/ui/InfoTip.tsx` (Radix Popover), for a short explanation most people don't need, kept out of the way: an 18 px info icon (in the text colour when alone, in `accent-text` with a line), alone (then the button is named by `label`) or with a short line that says who should read it (*Watching in someone else’s Plex Home? Read this first*), which is then the button's name. The note is an `overlay` card under it (at most 22 rem, inside the screen on a phone) with one or two short paragraphs. With a mouse it opens on hover and closes when the pointer leaves both; the keyboard's focus opens it and Escape or Tab away closes it, the focus staying on the button; on every device a press opens it and keeps it open, and another press, a press elsewhere or Escape closes it. The button has `aria-expanded`, and `aria-describedby` points at the note (`role="tooltip"`) while it is open; the button has a round `raised` background on hover, focus and while open, is at least 28 px square, and on touch 44 px |
| **Poster card** | poster 2:3, title (2 lines max), year muted, the user's status as a small chip; the whole card is the link |
| **Person card** | photo 2:3, name, role or job muted (jobs in amber for the key crew) |
| **Row** | a heading, an optional "All →" link, a horizontally scrolling list with snap; the last card can be "All N →" |
| **Plex mark** | Plex's own chevron, unchanged (Simple Icons' `plex`, 7.0.0), in Plex's yellow `#EBAF00` (`web/src/components/PlexLogo.tsx`). Only on the dark tile of the Plex card in Settings → Media servers; nowhere else (a bare chevron beside text reads as an arrow `›`, so not on buttons, headings or the Home step; the Android app has no Plex card, so no mark). Always decorative (`aria-hidden`): the word *Plex* stands beside it. Plex is a trademark of Plex, Inc.; the mark is used only to point at the integration. |
| **Rating tile** | source badge, big value, small count line; one per source |
| **Status chip** | color + word (and icon in the status picker) |
| **Fact list** | label (xs, muted) above value (base, ink), grouped with small uppercase captions |
| Skeleton | the shape of what is coming, no spinners for content |
| Waiting bar | Plex checks and reads (`PlexReadProgress`, same on the import page and in Settings): with counts, a filled bar whose width eases; without (checking servers, waiting to start), a spinner by the text and a third of the track running across it (`role="progressbar"`, `aria-busy`, `aria-valuetext`, no `aria-valuenow`). Reduced motion: the bar stays put and pulses softly, the spinner stands still |

## Navigation (approved on 2026-12-01)

- **Home first:** **Home** (`/`, a house icon) is the first item on every size class, above the Library group; the logo leads there too.
- **Library by type:** Movies, TV Series, Books and Manga: only the types the user's library holds (Books and Manga are off for a new account until turned on; they were announced as *Soon* until they were built). Anime has no item: it is a category of movie or series, found with the category filter. **Administration** (administrators only): **Catalog** with one entry per type and People, then **Users** and **Server settings** (`ServerCog` icon; in the rail, labelled *Server*). The **account** is not in the navigation: it sits in the top bar's right corner on every size class.
- **expanded:** a sidebar on the left (~248 px) with labels and counts.
- **One structure everywhere:** the same items in the same order on every size class — Home, then Library (Movies, TV Series), then for administrators Administration: Catalog with **Movies**, **People** and **TV Series** as separate items (with their counts where there is room), then Users and Server settings. A page never repeats the menu as tabs: the catalog page has a title naming its section (*Catalog · Movies*), and the current item of the menu is marked.
- **medium:** an icon rail (~76 px) with short labels, Home first; the administration part sits under a hairline, a small **Catalog** caption over three icons (Movies, People, Series; each named *Catalog: …* for assistive technology), then Users and Server (short for Server settings) under a hairline of their own; a long label (over 9 characters, such as *Пользователи*) is set in a smaller type to stay whole; if it still does not fit it wraps inside its item, never past the highlight.
- **compact:** a bottom bar (Home · Movies · Series · Search · Menu; Search focuses the field in the top bar); Menu opens a drawer with the navigation only.
- **Search, every size:** the results open under the field with **All · Movies · Series · Books · Manga · People** above them (a segmented control, every tab always: search finds every type). All shows the **Top result**, then a section per type under a small uppercase heading (four rows, then, when it found more, *All movies →* in the accent text colour, which opens the tab), the best-matching section first. Every row has a small label with its type ("Movie", "Series", "Book", "Manga", "Person"); a person's row has a round photo, what they are known for and one or two titles. A click or Enter on a row opens its page; rows that come later are added below, never above.
- **Library types** (decided on 2026-12-11, changed on 2026-12-12): a type turned off in Settings → Library means "my library doesn't hold it", so only what is the user's own goes: the type has no item in the sidebar, the rail, the bottom bar (then four items) or the drawer, Home's texts name the other type (*Find a movie*), and the sync screen's Plex library filter leaves out the Plex libraries of a type that is off (Settings → Media servers lists them all). Books and Manga have an item only while they are on (see Library by type). The catalog stays whole: the search keeps **All · Movies · Series · Books · Manga · People** and finds every type (a title of a type that is off has no *+ Add* in it), people and franchises show every type, and a title's own page (a movie, a series, a season) opens as usual. In place of Mine it has the plain **Add to library** button (also in the phone's bar, beside the trailer); it asks first (*Add series to your library?*, saying that series are turned on and My series appears in the menu), and *Add* turns the type on and adds the title with Plan to watch; until then a season has no ticks and the hero no *Change poster*. A title the library kept from before the type was turned off (its data is never deleted) shows in Mine *In your library* with its status chip and rating to read only (a series also its progress; a season its progress, without ticks), *Movies are turned off in your library.* and **Turn movies on** (or *series*), which turns the type on without a question and adds nothing; the phone's bar has the chip and the same button. Then Mine is as usual. Its old address (`/movies`, `/series`) shows *Series aren't in your library* (or *Movies…*), a line that what was added before is kept, and the primary **Add series to my library**, which turns the type on there and then. The administrator's catalog doesn't change.

- **Account (top bar, right corner, all sizes):** a round avatar button (36 px, 44 px touch target, `raised` ground, initials of the name, else of the e-mail); from 1024 px the short name beside it, below that the avatar alone. It opens a dropdown (`overlay`, right-aligned): name, e-mail and role small and muted, then **Settings** and, after a separator, **Sign out**. The top bar keeps the search; on a phone the brand is on the left.
- **Administrator's view** (decided on 2026-12-12): administrators only, in both states and on every size class, a round toggle button (44 px, like the bell) in the top bar just before the bell; its name is *Admin view* (*Вид администратора*) and it is pressed (`aria-pressed`) while the administration is shown, with a tooltip saying what the state means. On: a shield with a tick on an `amber/20` ground, the accent text colour. Off: a struck-out shield, `muted`, no ground. Off, the administrator sees exactly what an ordinary user sees, not more and not less: no Administration in the sidebar, the rail or the drawer, no **Edit categories**, no hints meant for the administrator (search without a TMDB key says nothing about the key), the account menu says *user*, and the administration's addresses (`/users`, `/catalog…`, `/server`) lead to Home as for a user. Only the interface changes: the role and its rights stay, the server answers as before. The choice is kept in the account (like the language and the theme), so it follows the administrator to every browser and to the Android app; it is shown at once, a short message (a toast, a snackbar in the app) says which view is now on once the server has kept it, and it goes back with an error message if the server refuses it. In the code every such place asks one hook (`useAdminView`, in Android `Account.adminView`), never the role itself. A new administrator starts with the view on.

## The movie page (approved on 2026-12-01)

- **Hero:** the backdrop full width and tall, darkened toward the bottom; over its lower part the poster (220 px on expanded, 100 px on compact) and next to it the title, meta (year · age badge · runtime · director), genres and **Watch the trailer** (on compact the trailer is in the action bar instead).
- **No backdrop:** the poster, blurred, becomes the ground and the hero is lower. **No pictures:** a calm brand ground and the title alone.
- **Below the hero, expanded:** a left rail (~260 px) that stays while the page scrolls, as long as it fits the window (a taller rail scrolls with the page, never in a scroll area of its own): **Mine** (status, my rating, added, remove), **Ratings** (one line per source: value, votes, a link out) and **Facts** (release date, countries, language, studios, budget and box office). The main column: overview, Cast & crew, More videos (all but the main trailer), Franchise.
- **compact and medium:** the ratings right under the hero (two columns on medium), then the main column, the facts last; on compact an **action bar** above the bottom bar: status · rate · trailer, so the user's own controls are always one tap away.

- **As built:** the two-column layout starts at **1024 px** (where the sidebar is), not at 840; the rail is 260 px. The hero keeps a dark navy scrim and white text in both themes (in light too, so text stays legible over any picture; it meets the light page with a hard edge). A movie in the library keeps the poster placeholder in the hero when it has no picture, so a poster can still be picked. **Videos:** the **Watch the trailer** button is translucent white on the hero (a ▶ icon button "Trailer" in the action bar on compact) and opens a dark overlay with a 16:9 player (up to 960 px) that exists only after the button is pressed — Video.js's default skin with amber accents (the captions button turns amber when captions are on) instead of YouTube's own bar; **More videos** is a row of 16:9 thumbnail cards (our own cached thumbnails, a play badge, the name over two lines, the kind muted) with the all-videos page at `/movies/:id/videos` (language chips, the selected video as a picture with a play button, groups by type).

## The series page (approved on 2026-12-03)

The movie page's layout and parts (hero, rail, action bar), so a series feels like the same app; the plan is [docs/tv-series.md](docs/tv-series.md).

- **Hero:** as a movie's, the meta line is years (`2022–` while it runs) · age rating · seasons · network. The poster has no picker yet.
- **Rail (expanded):** **Mine** (the five statuses, my rating, the progress bar, **Up next** with its still (the still and the name open the episode's page) and "Mark S2 E5 watched", or "up to date" with the next air date), then the **facts** (status, next episode, first and last aired, seasons and episodes, episode length, created by, network, countries, language, studios). The main column: overview, **Seasons** (a row of season posters with the user's count, Specials last), **Cast & crew** (the movie page's section, with the creators first and the episode counts; the full list at `/series/:id/credits`). Under 1024 px Mine comes first, the facts last; under 600 px the **action bar** has the status, the next episode's tick and the trailer.
- **Season view** (`/series/:id/seasons/:n`): the season's poster, name, year and counts, its progress and "Mark season watched"; the seasons as text tabs with the amber underline; the episodes as rows: a 16:9 still, number, name, date and runtime, two lines of overview (from 600 px), a round 44 px tick (filled `status-done` when watched, dashed and disabled before it airs) and a menu with "Watched up to here". Below the episodes, the season's own **Cast & crew** (the series page's section over this season's episodes, with the episode counts in the season; hidden when the season has no people, as Specials often do; the full list at `/series/:id/seasons/:n/credits`). An episode's still and texts open its page.
- **Episode page** (`/series/:id/seasons/:n/episodes/:e`, decided on 2026-12-13, the season view's look without a prototype): a breadcrumb (the series › the season, the way back), then the 16:9 still with, beside it from 840 px (under it below), `S1 · E3` (`Specials · E1` in Specials) and the finale's label, the name (`xl`), the date or *Airs …*, the runtime and TMDB's rating, and who directed and wrote it ("Directed by", "Written by", "Story by", each name a link to the person). Below, from 1024 px a 260 px rail with **Mine** beside the main column, under it one column: Mine has the episode's tick as a full-width button (*Mark S1 E3 watched*, pressed *Watched: S1 E3*), *Watched on …*, *Watched up to here* (not in Specials), its play in Plex; an episode not aired yet has no Mine (its date is under its name) unless Plex has a play of it, and with series turned off Mine is the title's `TypeOffMine`. The main column: the overview and **Cast & crew** (the season's section over the episode: the directors lead Main, then the guest stars, *Character · Guest star*, then the season's regular cast with their episodes in the season; the full list at `/series/:id/seasons/:n/episodes/:e/credits`). At the bottom, **Previous** and **Next** with the code and the name: through the season and on into the nearest regular season (season 1's last episode → season 2's first); Specials only among themselves. An episode the season doesn't have says *This series has no such episode.*
- **My series** (`/series`): My movies' grid and filters with the five statuses; each card says what is next and how many are left, with a small tick for the next episode; the line with the next episode's code and name opens that episode's page, the poster and title the series.

## Home (decided on 2026-12-11)

- **What it is for:** what the user is in the middle of. Home (`/`) shows only **Continue watching**: the movies and the series with the status *Watching*. My movies is at `/movies` (old links to `/` with its filters lead there).
- **Layout:** a page heading for assistive technology only (*Home*), then **Continue watching** as a section heading (`xl`) and one block per type, each with its own heading (`lg`: *Movies*, *TV Series*) and My movies' poster grid; a block with nothing in it is left out. Each block loads and shows on its own, from its list; the cards come by the user's last action with the title, newest first (a change of status or rating, an episode ticked, a play in Plex).
- **Cards:** the poster card of the library screens. A movie adds its progress in Plex when there is one (*In Plex: 40%* and a thin `status-watch` bar); a series adds the next episode (*Next: S1 E2 · 4 left*, then its name over two lines; the two lines are one link to the episode's page, named *S1 E2: <name>*, while the poster and title open the series and the tick opens nothing) and the small tick of My series, *Mark S1 E2 watched*, with *Undo* in the toast; a series with nothing aired left says *You're up to date*. The keyboard stays with the card as it changes: after the tick or Undo it is on the next episode's button (or on *You're up to date*), and when the series is finished and its card leaves, on the *Continue watching* heading. The last episode of a finished series doesn't change the status: the toast says *All episodes watched. Mark <title> as Watched?* with *Mark watched* and, after the next-episode tick, *Undo* (the same toast on the series, season and My series pages, without *Undo* where a season or *Watched up to here* was ticked); *Mark watched* sets the status and the card leaves, ignored it stays *Watching*. The other way round, unticking in a *Watched* series offers *Not all episodes are watched now. Mark <title> as Watching?* with *Mark watching*; ignored, it stays *Watched*.
- **A new user** (My movies and My series empty): a welcome (*Welcome to Framepage*, a line on what it is for) and numbered steps as `surface` cards: *Find a movie or a series* (a primary **Search** button that puts the keyboard in the top bar's search) and, only while no Plex account is connected, *Connect Plex* (a secondary link to Settings → Media servers).
- **Nothing in progress** (a library, but nothing *Watching*): Continue watching with a short note in a `surface` card and secondary links to **My movies** and **My series**.
- **Books and manga:** the ones with the status *Reading* are in Continue watching too, each type in a block of its own (*Books*, *Manga*); there is no separate Continue reading section.

## Categories of titles (decided on 2026-12-04)

Live action, animation, anime and documentary ([docs/title-categories.md](docs/title-categories.md)).

- **Filter:** in My movies, My series and the administrator's catalog (movies and series), a **segmented control** above the status filter: **All · Live action · Animation · Anime · Documentary**, one choice at a time (`raised` track, the chosen segment on `surface` with a small shadow); in My movies and My series each segment has its count. It scrolls sideways on a phone instead of wrapping, and the chosen segment is always scrolled into view (to the middle of the bar, never moving the page; without animation; the Android catalog does the same). The status chips under it count within the chosen category. Not in the search.
- **Labels:** on a movie's or a series' hero, before the genres: small amber pills with navy text (`bg-amber`, `text-brand`). Live action alone has no label (the ordinary case). The administrator's catalog shows the same labels on `amber/20` under a row's title.
- **Edit (administrators only):** a translucent white pill **Edit categories** (pencil icon) after the labels opens a dialog from 600 px and a bottom sheet under it: the four categories as checkboxes with a one-line hint each, **Save** (disabled with a message when nothing is chosen), **Cancel**, and **Back to automatic** when the categories were set by hand; then the hero says "Categories set by hand".

## Footer (decided on 2026-12-05)

- **Where:** at the end of every page, under the content and never fixed: across the content column (from the sidebar or rail to the edge), above a hairline (`line`), with the page's max width and gutters. On a phone its bottom padding keeps it clear of the bottom bar and of a page's action bar. On the sign-in, sign-up, first-run and new-password screens a compact, centered variant sits under the card.
- **What:** `xs` text in `muted`. **Powered by Framepage** (semibold, `ink`; a link to the repository in a new tab) and, for signed-in users, the server's version after a middle dot (tabular figures). TMDB's attribution always comes first (their data stays in the catalog even after the key is deleted): their logo, unchanged in shape and colour (TMDB's terms; their own colours read on both themes), 12 px tall so it is less prominent than Framepage's marks, linked to themoviedb.org (both links have 44 px touch targets), then their notice *"This product uses the TMDB API but is not endorsed or certified by TMDB."*
- **Layout:** from 600 px the attribution on the left and Powered by on the right, in one row; under 600 px stacked, the attribution first.

## Settings (decided on 2026-12-10)

- **Sections, in this order:** Profile (name, e-mail), Preferences (language, theme), Library (what the library holds: its types), Security (changing the password), Media servers (connecting Plex with a code, the Plex Home profile, the libraries read; *Import from Plex* and what is not matched are on the account's import page, `/media/import/:id`), API & MCP (access tokens). Each has its own address (`/settings/profile`, `/settings/preferences`, `/settings/library`, `/settings/security`, `/settings/media`, `/settings/api`). The server's own settings stay under Administration and are not repeated here.
- **From 768 px:** the page title *Settings*, then a menu of the sections on the left (13 rem, sticky; the items look like the sidebar's: icon and label, the current one in the amber selection and `aria-current`) and the chosen section on the right. `/settings` opens Profile.
- **Under 768 px:** `/settings` is the list of sections (one `surface` card, a row per section with its icon and a chevron, 56 px tall); a section opens on its own with a **‹ Settings** link back to the list above it (the browser's Back does the same).

## What will your library hold? (decided on 2026-12-11, renamed on 2026-12-12)

- **When:** once, before anything else, for an account that hasn't answered it: after sign-up, and at the first sign-in of an account made otherwise (the first administrator). It replaces every screen of the app at whatever address; Continue opens that address. Accounts that existed before were not asked.
- **Look:** the card of the sign-in screens (`AuthLayout`) with the heading *What will your library hold?*, the types as cards with a checkbox each (two columns from 420 px, one under it): **Movies** and **TV Series** (both ticked at first; a ticked card has an amber hairline and a faint amber ground), then **Books** and **Manga** (unticked at first). Under them *At least one type stays on.* (the last ticked box is disabled and described by it), *You can change this later in Settings → Library*, and the primary **Continue**.
- **Settings → Library:** the same cards in a section, with *What your library holds* under its heading and a hint (*a type you turn off leaves the menu, Home and the suggestions from Plex; search still finds every title; nothing is deleted*); a change is saved at once, with *Saved* as in Preferences.

## Connecting Plex (decided on 2026-12-16)

- **No popup:** *Connect Plex* opens the Plex card in Settings → Media servers into steps on the page (`raised` ground, a hairline): a title, the steps *Code*, *Profile*, *Connected* (numbered, the current one marked), then the step itself; *Cancel* collapses it and gives the focus back to *Connect Plex*; *Done* gives it to the heading of the account just connected. On a phone the same, in one column.
- **Code:** one line, *Open plex.tv/link and enter this code*; the code big (mono, 3xl) with *Copy code* and *Open plex.tv/link* beside it and right under the code, muted, how long it still lives (*Expires in 14:32*); under them the ⓘ note for those who watch in someone else’s Plex Home. A muted line of its own says when the page checks next (*Checking every 10 seconds… next check in 3 s*); while a check runs, the same line shows a small spinner and *Checking now…* for at least 1.5 s, and the line never changes its height; what changes (*Not entered yet — we keep checking.*, the last minute, *The code expired.*) is read out once, the countdowns are not. A check starts ten seconds after the previous one started. Actions: *Get a new code* (ghost, left), *Cancel*, *Code entered* (primary; only a press shows it working). Expired: in the code's place, the same size, *The code expired.* with *Get a new code* (primary); the row of buttons and the step keep their height (*Code entered* plainly unavailable), on a phone too. **Getting a code** (the first one, or *Get a new code*): the code's panel keeps its place and size (the first time a placeholder of the code's size); a translucent veil covers it with a spinner and *Getting a code from plex.tv…* / *Getting a new code…*, nothing under it can be used (`aria-busy`), and *Code entered* is plainly unavailable (a muted, disabled button); then the new code and its countdown show in the same panel. A failure lifts the veil and shows the error with *Start again*.
- **Profile:** *Code entered.* in `status-done`, then *Who are you?* with the profiles as before. **Connected:** *Plex connected.* and *Done*.

## Screens (to be redesigned in this order)

1. **Movie page:** as in [The movie page](#the-movie-page-approved-on-2026-12-01-c) above.
2. **My movies:** a poster grid with the status filter and sort; a compact list view as an option.
3. **Search:** results as poster cards; the catalog first, then TMDB.
4. Then person, franchise, full credits, settings, server settings and the admin catalog.

## How a screen is designed and checked

1. Read this file and the `frontend-design` skill; write the screen's plan (what it is for, its layout per size class, which components).
2. A prototype the owner approves (rule 2 of `AGENTS.md`).
3. Build it from the components and tokens; no one-off colors, sizes or radii.
4. Check: Playwright screenshots at 390, 768 and 1280 px in both themes; keyboard focus visible everywhere; contrast as above; no horizontal page scroll; reduced motion.

## References

- [Refactoring UI](https://refactoringui.com) — hierarchy, spacing, color.
- [Material 3 window size classes](https://m3.material.io/foundations/layout/applying-layout/window-size-classes) — layouts per width.
- [Laws of UX](https://lawsofux.com) — the review checklist.
- [Utopia](https://utopia.fyi) — fluid type and space.
- Domain: Letterboxd (posters, ratings, lists), Trakt (statuses, progress), Plex (the cinematic dark look), MDBList (cast & crew).
