# Framepage

A self-hosted tracker of what you watch and read: each user keeps a private list of titles (movies, series, manga and books) with their own statuses and ratings and links their media servers if they wish

## Language

### Catalog

**Title**:
Anything a User can track: a movie or a series today, a manga or a book later. **Movie**, **Series**, **Manga** and **Book** are its types; every Title has exactly one.

**Kind**:
What sort of picture a Title is: Live action, Animation, Anime or Documentary. A Title has one or more, set automatically and editable by the Administrator. It is not the Title's type and not a TMDB genre.

**Catalog**:
The collection of Titles and Persons shared by every User, filled from TMDB. It holds whatever anyone has opened or added; My list holds only what one User chose.

**Import**:
The first fetch of a Title or a Person from TMDB, when it is not yet in the Catalog

**Refresh**:
Bringing an already imported Title up to date from TMDB on a schedule. It leaves a User's own data (My list, Ratings, watched Episodes) alone, except that an Episode TMDB has removed is deleted together with its watched marks.

### My list

**My list**:
A user's own list of Titles, as a whole

**Home**:
The first screen of the app: what the User is in the middle of. Today it holds only Continue watching; My list of Movies has its own address (`/movies`).

**Continue watching**:
The part of Home with the Titles whose Status is Watching, a Series with its next Episode. Books and manga would get a Continue reading of their own.

**List entry**:
A User's own data about a Title from the Catalog: its status and the User's rating. My list is made of List entries.

### Users and media accounts

**User**:
A person with a sign-in to Framepage

**Session**:
One sign-in of a User on a browser or an app; it lasts 30 days and ends when they sign out there, change their password elsewhere, or are blocked

**Device session**:
A Session of an app (Android): the app signs in with the e-mail and password, keeps the Session's key and sends it with every request. It carries the name of the device and has the same rights as a Session in the browser; it is not an Access token.

**Media account**:
An account on a media service, such as a plex.tv account. **Plex account** is one on Plex; a profile of a **Plex Home** (a household's shared Plex account with one profile per person, some managed and some with a PIN) counts as a Plex account of its own.

**Media account link**:
The tie between one User and one Media account that lets Framepage read that account's watch history, made by the User: a code entered on plex.tv/link by whoever is signed in to the right Plex account (the User, or the owner of their Plex Home), then the User's own profile when the Plex Home has several. One Media account has at most one link.

### Media servers

**Media server**:
A server that holds a person's movies and series, such as a Plex Media Server. It is shared: the accounts of several Users can open the same one.

**Media server library**:
A section of a Media server that holds one sort of files, movies or series

**Media item**:
A movie, a series or an episode on a Media server library. It is a record of what the server holds, not a Title of the catalog.

**Matched media item**:
A Media item for which Framepage has found the Title of the catalog it stands for. The sync does the matching; the User does not choose it.

**Unmatched media item**:
A Media item for which Framepage could not find the Title it stands for, for example because the server has no ids for it. Framepage keeps it and lists it as not matched, but it brings no Suggestions and gets no "On your server" mark.

### Suggestions

**Sync**:
Framepage reading a Media server: its libraries, and what each linked Media account watched, started and rated. The screen where the results are reviewed is the **Sync screen**.

**Suggestion**:
One proposed change to My list based on what a User watched or rated on a Media server: add a Title, change its status, tick episodes or copy a rating. The User accepts or declines it.

**Bell**:
The counter in the interface that gathers what waits for the User's decision, such as Suggestions and problems with a Media server that last

**Sync screen**:
The screen where the User ticks which Suggestions to accept

### Ratings

**Rating**:
The mark out of 10 that a User gives a Title in Framepage. It is kept in the List entry; a List entry with the status Plan to watch has none.

**Plex rating**:
The mark a User gave the same Title in Plex. Framepage shows it and can offer it as a Suggestion, but it never becomes the Rating by itself.

**TMDB rating**:
The average mark a Title has on TMDB, with its number of votes. It does not depend on the User.

### Series

**Season**:
A numbered part of a Series. **Specials** is the extra season 0 with bonus episodes; it does not count towards Progress.

**Episode**:
One installment of a Season

**Aired episode**:
An Episode that has already come out. Progress counts only these; an Episode that has not come out is "not aired yet".

**Watched episode**:
An Episode the User has ticked as watched

**Progress**:
How many of a Series' Aired episodes the User has watched

### Statuses

**Status**:
Where a Title stands for the User, kept in its List entry. The statuses a Title can have depend on its type: a Movie has four, a Series has five (it adds Paused).

**Plan to watch**:
The User intends to watch the Title. A List entry with this status has no Rating.

**Watching**:
The User has started the Title and has not finished it

**Paused**:
The User has stopped a Series for now and means to come back. Series only.

**Watched**:
The User has finished the Title. For a Series that has ended, this follows when every regular Episode is watched.

**Dropped**:
The User started the Title and will not finish it

### People

**Person**:
An actor or a member of the crew of a Title, with a page of their own

**Cast**:
The actors of a Title. **Crew** is everyone else who worked on it, such as the director and the writers.

**Credit**:
One tie between a Person and a Title: the character they played or the job they did on it

**Filmography**:
Every Title a Person has a Credit on, including Titles not yet in the catalog, grouped by job

### Administration

**Administrator**:
A User who manages the server: its settings, the TMDB key, the other Users and the Refresh of the Catalog. The first User of a new server is created as the Administrator.

**Block**:
Stopping a User from using Framepage without deleting anything: they are signed out everywhere, cannot sign in, and their access tokens stop working until the Administrator unblocks them

**Delete (a User)**:
Removing a User together with their list, Ratings and Media account links for good

### AI assistants

**Access token**:
A personal key a User creates in Settings so an AI assistant can use their My list through MCP, and nothing else of theirs. It has a name and a permission level, may have an expiry, and is shown once. Deleting it revokes it at once.

**Read only / Read and change**:
The two permission levels of an Access token. Read only lets the assistant look things up; Read and change also lets it change My list. For now assistants work with Movies only.

### Watching on a media server

**Play**:
One viewing of a Title or an Episode on a Media server, with its date and server. A replay is a new Play.

**Watch history**:
All the Plays of a User on the Media servers their Media account links reach

**Playback position**:
The point where a User stopped a Title or an Episode on a Media server, shown as a percentage and a time. It is not Progress, which belongs to a Series in My list.

**On your server**:
The mark on a Title that a Matched media item for it sits in a Media server library one of the User's Media accounts can open. My list can be filtered by it.
