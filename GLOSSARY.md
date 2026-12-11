# Framepage

A self-hosted tracker of what you watch and read: each user keeps a private list of titles (movies, series, manga and books) with their own statuses and ratings and links their media servers if they wish

## Language

**Title**:
Anything a user can track: a movie, a series, a manga or a book. **Title** is the common word for all of them.

**Title type**:
The type of a title; each title has exactly one of these:
- **Movie**: a standalone title watched as a whole
- **Series**: a title released in episodes and watched episode by episode; the episodes may be grouped in seasons
- **Manga**: comics in the manga tradition: Japanese manga, Korean manhwa, Chinese manhua and others like them, read in chapters and volumes
- **Book**: a book to read: fiction or non-fiction, light novels included

**Category**:
What sort of title it is within its type; each title type has its own set of categories, and a title has one or more of them:
- **Movie**: live action, animation, anime, documentary
- **Series**: live action, animation, anime, documentary
- **Manga**: manga, manhwa, manhua, manfra, OEL manga
- **Book**: fiction, non-fiction, light novel

Categories are set automatically and can be changed by the administrator; a category is not a genre.

### Catalog

**Catalog**:
The collection of titles and persons shared by every user, filled from TMDB. It holds whatever anyone has opened or added; My list holds only what one user chose.

**Import**:
The first fetch of a title or a person from TMDB, when it is not yet in the catalog

**Refresh**:
Bringing an already imported title up to date from TMDB on a schedule. It leaves a user's own data (My list, ratings, watched episodes) alone, except that an episode TMDB has removed is deleted together with its watched marks.

### My list

**My list**:
A user's own list of titles, as a whole

**Home**:
The first screen of the app: what the user is in the middle of. Today it holds only Continue watching; My list of movies has its own address (`/movies`).

**Continue watching**:
The part of Home with the titles whose status is Watching, a series with its next episode. Books and manga would get a Continue reading of their own.

**Tracked types**:
The types of titles a user follows, chosen in Settings → Tracking and asked once at the start. A type that is not tracked is hidden from the navigation, search, Home, suggestions, the bell and the AI assistants' tools, and can't be added or changed in My list, but none of the user's data is deleted. Titles themselves still open for everyone. At least one type is always tracked, and a type added later starts not tracked. The administrator's catalog screens ignore it.

**List entry**:
A user's own data about a title from the catalog: its status and the user's rating. My list is made of list entries.

### Users and media accounts

**User**:
A person with a sign-in to Framepage

**Session**:
One sign-in of a user on a browser or an app; it lasts 30 days and ends when they sign out there, change their password elsewhere, or are blocked

**Device session**:
A session of an app (Android): the app signs in with the e-mail and password, keeps the session's key and sends it with every request. It carries the name of the device and has the same rights as a session in the browser; it is not an access token.

**Media account**:
An account on a media service, such as a plex.tv account. **Plex account** is one on Plex; a profile of a **Plex Home** (a household's shared Plex account with one profile per person, some managed and some with a PIN) counts as a Plex account of its own.

**Media account link**:
The tie between one user and one media account that lets Framepage read that account's watch history, made by the user: a code entered on plex.tv/link by whoever is signed in to the right Plex account (the user, or the owner of their Plex Home), then the user's own profile when the Plex Home has several. One media account has at most one link.

### Media servers

**Media server**:
A server that holds a person's movies and series, such as a Plex Media Server. It is shared: the accounts of several users can open the same one.

**Media server library**:
A section of a media server that holds one sort of files, movies or series

**Media item**:
A movie, a series or an episode on a media server library. It is a record of what the server holds, not a title of the catalog.

**Matched media item**:
A media item for which Framepage has found the title of the catalog it stands for. The sync does the matching; the user does not choose it.

**Unmatched media item**:
A media item for which Framepage could not find the title it stands for, for example because the server has no ids for it. Framepage keeps it and lists it as not matched, but it brings no suggestions and gets no "On your server" mark.

### Suggestions

**Sync**:
Framepage reading a media server: its libraries, and what each linked media account watched, started and rated. The screen where the results are reviewed is the **Sync screen**.

**Suggestion**:
One proposed change to My list based on what a user watched or rated on a media server: add a title, change its status, tick episodes or copy a rating. The user accepts or declines it.

**Bell**:
The counter in the interface that gathers what waits for the user's decision, such as suggestions and problems with a media server that last

**Sync screen**:
The screen where the user ticks which suggestions to accept

### Ratings

**Rating**:
The mark out of 10 that a user gives a title in Framepage. It is kept in the list entry; a list entry with the status Plan to watch has none.

**Plex rating**:
The mark a user gave the same title in Plex. Framepage shows it and can offer it as a suggestion, but it never becomes the rating by itself.

**TMDB rating**:
The average mark a title has on TMDB, with its number of votes. It does not depend on the user.

### Series

**Season**:
A numbered part of a series. **Specials** is the extra season 0 with bonus episodes; it does not count towards progress.

**Episode**:
One installment of a season

**Aired episode**:
An episode that has already come out. Progress counts only these; an episode that has not come out is "not aired yet".

**Watched episode**:
An episode the user has ticked as watched

**Progress**:
How many of a series' aired episodes the user has watched

### Statuses

**Status**:
Where a title stands for the user, kept in its list entry. The statuses a title can have depend on its type: a movie has four, a series has five (it adds Paused).

**Plan to watch**:
The user intends to watch the title. A list entry with this status has no rating.

**Watching**:
The user has started the title and has not finished it

**Paused**:
The user has stopped a series for now and means to come back. Series only.

**Watched**:
The user has finished the title. For a series that has ended, this follows when every regular episode is watched.

**Dropped**:
The user started the title and will not finish it

### People

**Person**:
An actor or a member of the crew of a title, with a page of their own

**Cast**:
The actors of a title. **Crew** is everyone else who worked on it, such as the director and the writers.

**Credit**:
One tie between a person and a title: the character they played or the job they did on it

**Filmography**:
Every title a person has a credit on, including titles not yet in the catalog, grouped by job

### Administration

**Administrator**:
A user who manages the server: its settings, the TMDB key, the other users and the refresh of the catalog. The first user of a new server is created as the administrator.

**Block**:
Stopping a user from using Framepage without deleting anything: they are signed out everywhere, cannot sign in, and their access tokens stop working until the administrator unblocks them

**Delete (a User)**:
Removing a user together with their list, ratings and media account links for good

### AI assistants

**Access token**:
A personal key a user creates in Settings so an AI assistant can use their My list through MCP, and nothing else of theirs. It has a name and a permission level, may have an expiry, and is shown once. Deleting it revokes it at once.

**Read only / Read and change**:
The two permission levels of an access token. Read only lets the assistant look things up; Read and change also lets it change My list. For now assistants work with movies only.

### Watching on a media server

**Play**:
One viewing of a title or an episode on a media server, with its date and server. A replay is a new play.

**Watch history**:
All the plays of a user on the media servers their media account links reach

**Playback position**:
The point where a user stopped a title or an episode on a media server, shown as a percentage and a time. It is not progress, which belongs to a series in My list.

**On your server**:
The mark on a title that a matched media item for it sits in a media server library one of the user's media accounts can open. My list can be filtered by it.
