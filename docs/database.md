# Database

Framepage keeps everything in one SQLite file, `framepage.db` in the data folder (see [Development](development.md#database) for WAL mode, the driver and how migrations run). This page describes what is inside: every table, its columns and how the tables are linked. It is updated together with every migration.

## Diagram

```mermaid
erDiagram
    users ||--o{ sessions : "signs in as"

    users {
        INTEGER id PK
        TEXT email UK "lower-case"
        TEXT display_name "'' = not set"
        TEXT password_hash "argon2id"
        TEXT role "admin | user"
        TEXT locale "ru | en | NULL = not chosen"
        TEXT theme "system | light | dark"
        TEXT created_at
    }
    sessions {
        TEXT id PK "SHA-256 of the cookie token"
        INTEGER user_id FK
        TEXT created_at
        TEXT expires_at
    }
    login_attempts {
        TEXT key PK "email:<address> or ip:<address>"
        INTEGER failures
        TEXT window_start
        TEXT locked_until "NULL = not locked"
    }
    app_settings {
        TEXT key PK
        TEXT value
        TEXT updated_at
    }
    goose_db_version {
        INTEGER id PK
        INTEGER version_id "migration number"
        INTEGER is_applied
        TIMESTAMP tstamp
    }
```

One user has any number of sessions (one per signed-in browser or app). `login_attempts`, `app_settings` and `goose_db_version` stand on their own.

## Conventions

These apply to Framepage's own tables. `goose_db_version` belongs to goose and follows its own format (not `STRICT`, `TIMESTAMP` column, times like `2026-11-29 00:33:30`).

- **Tables are `STRICT`**: SQLite refuses a value of the wrong type instead of storing it anyway.
- **Ids** are `INTEGER PRIMARY KEY` (SQLite's row id), except where noted.
- **Times** are `TEXT` in UTC, ISO 8601 with milliseconds: `2026-11-29T14:05:31.204Z`. Sorting them as text sorts them by time.
- **Foreign keys** are enforced (`PRAGMA foreign_keys = ON`).
- **Empty text instead of NULL** for optional text: `''` means "not set". The exception is a choice that has a different meaning when it was never made, like `users.locale` (`NULL` = not chosen yet, the browser's language is used).

## Tables

### `users` — accounts

Added in `0002_accounts.sql`; `locale` and `theme` came with `0003_user_preferences.sql`. The first account, created by `POST /api/setup`, is the administrator.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | account id, used in the API |
| `email` | TEXT | not null, unique | the account name; trimmed and lower-cased before it is stored, so unique regardless of case |
| `display_name` | TEXT | not null, default `''` | the name shown in the interface; `''` = not set, clients show the e-mail |
| `password_hash` | TEXT | not null | argon2id hash in PHC format, with its parameters; never sent to clients |
| `role` | TEXT | not null, `admin` or `user` | what the account may do |
| `locale` | TEXT | nullable, `ru` or `en` | the interface language the user chose; `NULL` = not chosen yet, clients use the browser's language |
| `theme` | TEXT | not null, default `system`, `system`, `light` or `dark` | the interface theme; `system` follows the device's light or dark setting |
| `created_at` | TEXT | not null, default now | when the account was created |

`display_name`, `locale` and `theme` are changed by `PATCH /api/me`. Accounts that existed before `0003` get `locale` `NULL` and `theme` `system`.

Example rows:

| id | email | display_name | password_hash | role | locale | theme | created_at |
|---|---|---|---|---|---|---|---|
| 1 | `admin@example.com` | `''` | `$argon2id$v=19$m=19456,t=2,p=1$c2FsdC4uLg$a2V5Li4u` (shortened) | `admin` | `NULL` | `system` | `2026-11-29T14:05:31.204Z` |
| 2 | `anna@example.com` | `Anna` | `$argon2id$v=19$m=19456,t=2,p=1$c2FsdC4uLg$a2V5Li4u` (shortened) | `user` | `ru` | `dark` | `2026-11-29T15:12:08.640Z` |

### `sessions` — signed-in browsers

Added in `0002_accounts.sql`. One row per sign-in. The browser keeps a random token in the `framepage_session` cookie; the table stores only its SHA-256, so the tokens can't be read from a copy of the database.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | TEXT | primary key | SHA-256 of the cookie token, 64 hex characters |
| `user_id` | INTEGER | not null, → `users.id`, `ON DELETE CASCADE` | whose session it is; deleting the account deletes its sessions |
| `created_at` | TEXT | not null | when the user signed in |
| `expires_at` | TEXT | not null | 30 days after sign-in; an expired session no longer signs anyone in |

Index `sessions_user_id` on `user_id` — finding all sessions of an account.

Example row:

| id | user_id | created_at | expires_at |
|---|---|---|---|
| `9f86d081884c7d65…` (64 hex) | 1 | `2026-11-29T14:05:31.311Z` | `2026-12-29T14:05:31.311Z` |

Signing out deletes the row.

### `login_attempts` — failed sign-ins

Added in `0004_login_attempts.sql`. Counts failed sign-ins to stop password guessing; the rules are in [Development](development.md#accounts-and-security). One row per counted thing, in the `key` column:

- `email:<e-mail>` — the trimmed, lower-cased e-mail that was typed, also when no account has it, so the answer never reveals whether one exists;
- `ip:<address>` — the client address of the connection (never `X-Forwarded-For`, which anyone can send).

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `key` | TEXT | primary key | what is counted, as above (an e-mail key is cut to 254 characters) |
| `failures` | INTEGER | not null | failed attempts in the current window |
| `window_start` | TEXT | not null | when the first of them happened; failures add up for 15 minutes from here, then the count starts over |
| `locked_until` | TEXT | nullable | sign-in is refused until this time; `NULL` = not locked |

When `failures` reaches the limit (the administrator's `login_max_attempts` for an e-mail, 4 times as many for an address), `locked_until` is set 15 minutes ahead. A successful sign-in deletes the e-mail's row. A row whose window and lock have both passed is useless and is deleted by the hourly cleanup (which also deletes expired sessions). The counters live in the database, so restarting the server doesn't reset them.

Example rows (the limit for an e-mail is 5):

| key | failures | window_start | locked_until |
|---|---|---|---|
| `email:anna@example.com` | 5 | `2026-11-29T16:02:10.114Z` | `2026-11-29T16:17:44.902Z` |
| `ip:127.0.0.1` | 6 | `2026-11-29T16:02:10.114Z` | `NULL` |

### `app_settings` — server-wide settings

Added in `0001_init.sql`. Key/value pairs for settings of the whole server. A key that has never been set simply has no row, and the server then uses its default.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `key` | TEXT | primary key | setting name |
| `value` | TEXT | not null | setting value as text |
| `updated_at` | TEXT | not null, default now | when it was last changed |

Known keys:

| Key | Values | Default (no row) | Meaning |
|---|---|---|---|
| `registration_open` | `1` = anyone may sign up, `0` = closed; any other value counts as closed | closed | whether `POST /api/register` accepts new accounts; changed by an administrator with `PUT /api/admin/registration` |
| `tmdb_key` | a JSON object: `sealed` (the key **encrypted** with AES-256-GCM, base64), `format` (`token` or `api_key`), `last4` (last 4 characters, to recognise it), `checkedAt` (when TMDB accepted it) | no key | the server's TMDB key; set by an administrator with `PUT /api/admin/tmdb`, removed with `DELETE`. The key itself is never stored in plain text: the encryption key is the file `secret.key` in the data folder (back it up with the database, never commit it) |
| `login_max_attempts` | a whole number from 3 to 20; anything else counts as the default | `5` | failed sign-ins for one e-mail before it is locked (one client address gets 4 times as many); changed by an administrator with `PUT /api/admin/security` |

Example rows:

| key | value | updated_at |
|---|---|---|
| `registration_open` | `1` | `2026-11-29T14:20:07.518Z` |
| `login_max_attempts` | `8` | `2026-11-29T14:25:41.060Z` |
| `tmdb_key` | `{"sealed":"<encrypted, base64>","format":"token","last4":"wxyz","checkedAt":"2026-11-29T14:30:02.117Z"}` | `2026-11-29T14:30:02.121Z` |

### `goose_db_version` — applied migrations

Created and kept by [goose](https://github.com/pressly/goose), not by Framepage's own migrations. Don't change it by hand.

| Column | Type | Meaning |
|---|---|---|
| `id` | INTEGER | row number (autoincrement) |
| `version_id` | INTEGER | the number in the migration file name: `2` for `0002_accounts.sql`; `0` is goose's own starting row |
| `is_applied` | INTEGER | `1` = applied |
| `tstamp` | TIMESTAMP | when it was applied (UTC) |

Example rows on a fresh database:

| id | version_id | is_applied | tstamp |
|---|---|---|---|
| 1 | 0 | 1 | `2026-11-29 00:33:30` |
| 2 | 1 | 1 | `2026-11-29 00:33:30` |
| 3 | 2 | 1 | `2026-11-29 00:33:30` |
| 4 | 3 | 1 | `2026-11-29 00:33:30` |
| 5 | 4 | 1 | `2026-11-29 00:33:30` |

## Migrations

| File | What it adds |
|---|---|
| `0001_init.sql` | `app_settings` |
| `0002_accounts.sql` | `users`, `sessions` |
| `0003_user_preferences.sql` | `users.locale`, `users.theme` |
| `0004_login_attempts.sql` | `login_attempts` |
