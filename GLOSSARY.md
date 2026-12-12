# Framepage

A self-hosted tracker of what you watch and read: each user keeps a private library of titles (movies, series, manga and books) with their own statuses and ratings and links their media servers if they wish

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

**Catalog**:
The collection of titles and people on the server

**Home**:
The first screen the user sees after signing in: a personal overview of what matters to them right now

### Library

**Library**:
A user's own titles of every type, with their statuses and ratings; each user has their own. In the app it is shown by type: My movies, My series, My manga, My books

**Library entry**:
A user's own data about a title from the catalog: its status and the user's rating. A library is made of library entries.

**Rating**:
The mark out of 10 that a user gives a title

**Status**:
Where a title stands for the user; each title type has its own set of statuses, and a library entry has exactly one of them:
- **Movie**: plan to watch, watching, watched, dropped
- **Series**: plan to watch, watching, paused, watched, dropped
- **Manga**: plan to read, reading, paused, read, dropped
- **Book**: plan to read, reading, paused, read, dropped

### Accounts

**Account**:
A user's record in Framepage: their e-mail, password, settings and role. The library, sessions and access tokens belong to it.

**User**:
A person who has an account in Framepage

**Administrator**:
A user whose account has the administrator role: they manage the server's settings, the catalog and the other accounts

**Session**:
One sign-in to an account in a browser or in the app; it lasts until the user signs out there or it expires

### Media servers

**Media server**:
A server that stores movies and series and streams them to its viewers, such as Plex Media Server

**Media server account**:
An account on a media service such as Plex

**Media server item**:
A movie, a series or an episode on a media server

### People

**Person**:
Someone who worked on a title, such as an actor, a director or an author, with a page of their own

**Credit**:
One tie between a person and a title: the role they played or the job they did on it
