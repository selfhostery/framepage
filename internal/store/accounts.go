package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Errors callers can check with errors.Is.
var (
	ErrNotFound           = errors.New("store: not found")
	ErrAlreadySetUp       = errors.New("store: an administrator already exists")
	ErrEmailTaken         = errors.New("store: e-mail is already in use")
	ErrLibraryEntryExists = errors.New("store: the title is already in the library")
	// ErrPasswordChanged: the account's password changed (or the account is
	// gone) since the sign-in checked it, so no session is created.
	ErrPasswordChanged = errors.New("store: the password changed during sign-in")
	// ErrRatingNotAllowed: a planned title can't have a rating (see RatingAllowed).
	ErrRatingNotAllowed = errors.New("store: a planned title has no rating")
	// ErrBlocked: the account is blocked, so it gets no session (and its access
	// tokens are not accepted).
	ErrBlocked = errors.New("store: the account is blocked")
)

// Role of an account.
type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

// Account is a user's record in Framepage. PasswordHash never leaves the server.
type Account struct {
	ID int64
	// Email identifies the account (stored lower-case).
	Email string
	// DisplayName is optional ("" = not set).
	DisplayName  string
	PasswordHash string
	Role         Role
	// Locale is one of Languages; nil = not chosen (the browser language is used).
	Locale *string
	// Theme is "system", "light" or "dark".
	Theme string
	// AdminView: an administrator sees the administration in clients (false:
	// they show what an ordinary user sees). Only interface; the role decides
	// the rights.
	AdminView bool
	CreatedAt time.Time
	// BlockedAt is when the administrator blocked the account; nil = not blocked.
	BlockedAt *time.Time
	// LibraryTypes are the types of titles the user's library holds, in TitleTypes'
	// order; never empty. A type not in it is turned off for the user.
	LibraryTypes []string
	// LibraryTypesChosen: the user has answered "What will your library hold?".
	LibraryTypesChosen bool
}

// TitleTypes are the types of titles a library can hold today, in their order.
// A type added later starts turned off for every account (see 0031 and 0035):
// books came with 0039, manga with 0041.
var TitleTypes = []string{TitleTypeMovie, TitleTypeSeries, TitleTypeBook, TitleTypeManga}

// HasLibraryType reports whether the user's library holds titles of the type.
func (u Account) HasLibraryType(typ string) bool { return slices.Contains(u.LibraryTypes, typ) }

const timeFormat = "2006-01-02T15:04:05.000Z07:00"

// Times are stored as UTC text in a fixed format, so comparing them in SQL
// (expires_at > ?) orders them correctly.
func formatTime(t time.Time) string { return t.UTC().Format(timeFormat) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339Nano, s) }

const accountColumns = `u.id, u.email, u.display_name, u.password_hash, u.role, u.locale, u.theme, u.admin_view, u.created_at, u.blocked_at,
	u.library_types_chosen, (SELECT group_concat(lt.type) FROM account_library_types lt WHERE lt.account_id = u.id)`

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var u Account
	var created string
	var blocked, types sql.NullString
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.Role, &u.Locale, &u.Theme, &u.AdminView, &created, &blocked,
		&u.LibraryTypesChosen, &types); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Account{}, ErrNotFound
		}
		return Account{}, err
	}
	t, err := parseTime(created)
	if err != nil {
		return Account{}, fmt.Errorf("account %d created_at: %w", u.ID, err)
	}
	u.CreatedAt = t
	if blocked.Valid {
		b, err := parseTime(blocked.String)
		if err != nil {
			return Account{}, fmt.Errorf("account %d blocked_at: %w", u.ID, err)
		}
		u.BlockedAt = &b
	}
	have := strings.Split(types.String, ",")
	for _, typ := range TitleTypes {
		if slices.Contains(have, typ) {
			u.LibraryTypes = append(u.LibraryTypes, typ)
		}
	}
	return u, nil
}

// HasAccounts reports whether any account exists (false = first run).
func (s *Store) HasAccounts(ctx context.Context) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM accounts LIMIT 1`).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// CreateFirstAdmin creates the administrator, but only while there are no
// accounts at all. The check and the insert are one statement, so two setup
// requests racing each other can't both win.
func (s *Store) CreateFirstAdmin(ctx context.Context, email, passwordHash string) (Account, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (email, display_name, password_hash, role)
		SELECT ?, '', ?, 'admin'
		WHERE NOT EXISTS (SELECT 1 FROM accounts)`,
		email, passwordHash)
	if err != nil {
		return Account{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Account{}, ErrAlreadySetUp
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Account{}, err
	}
	return s.AccountByID(ctx, id)
}

// CreateAccount adds an account; email must already be lower-case. ErrEmailTaken
// if an account with that e-mail exists (decided by the UNIQUE constraint, so
// two racing sign-ups can't both win).
func (s *Store) CreateAccount(ctx context.Context, email, passwordHash string, role Role) (Account, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO accounts (email, display_name, password_hash, role) VALUES (?, '', ?, ?)`,
		email, passwordHash, role)
	if isUniqueViolation(err) {
		return Account{}, ErrEmailTaken
	}
	if err != nil {
		return Account{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Account{}, err
	}
	return s.AccountByID(ctx, id)
}

// RegisterAccount creates a regular account, but only while registration is
// open: the check and the insert are one statement, so closing registration
// also stops sign-ups that were already on their way (hashing the password).
// ErrRegistrationClosed when closed, ErrEmailTaken when the e-mail is in use.
func (s *Store) RegisterAccount(ctx context.Context, email, passwordHash string) (Account, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (email, display_name, password_hash, role)
		SELECT ?, '', ?, ?
		WHERE EXISTS (SELECT 1 FROM app_settings WHERE key = ? AND value = '1')`,
		email, passwordHash, RoleUser, settingRegistrationOpen)
	if isUniqueViolation(err) {
		return Account{}, ErrEmailTaken
	}
	if err != nil {
		return Account{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Account{}, err
	}
	if n == 0 {
		return Account{}, ErrRegistrationClosed
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Account{}, err
	}
	return s.AccountByID(ctx, id)
}

// AccountByID loads an account.
func (s *Store) AccountByID(ctx context.Context, id int64) (Account, error) {
	return scanAccount(s.db.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts u WHERE u.id = ?`, id))
}

// AccountByEmail loads an account by its (lower-case) e-mail.
func (s *Store) AccountByEmail(ctx context.Context, email string) (Account, error) {
	return scanAccount(s.db.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts u WHERE u.email = ?`, email))
}

// Profile is a partial update of the account: nil fields stay as they are.
// DisplayName "" clears the name. Values must be validated by the caller;
// the database CHECKs are the last line of defence.
type Profile struct {
	DisplayName *string
	Locale      *string
	Theme       *string
	AdminView   *bool
	// LibraryTypes, when not nil, become the user's library types (at least
	// one, each of TitleTypes), and mark the choice made.
	LibraryTypes []string
}

// UpdateProfile saves the given fields in one transaction and returns the
// updated account.
func (s *Store) UpdateProfile(ctx context.Context, accountID int64, p Profile) (Account, error) {
	if p.LibraryTypes != nil && len(p.LibraryTypes) == 0 {
		return Account{}, errors.New("store: a library holds at least one type")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	// The UPDATE comes first: the write lock is taken at once (see UpsertTitle).
	res, err := tx.ExecContext(ctx, `
		UPDATE accounts SET
			display_name = COALESCE(?, display_name),
			locale = COALESCE(?, locale),
			theme = COALESCE(?, theme),
			admin_view = COALESCE(?, admin_view),
			library_types_chosen = MAX(library_types_chosen, ?)
		WHERE id = ?`,
		p.DisplayName, p.Locale, p.Theme, p.AdminView, p.LibraryTypes != nil, accountID)
	if err != nil {
		return Account{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Account{}, ErrNotFound
	}
	if p.LibraryTypes != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM account_library_types WHERE account_id = ?`, accountID); err != nil {
			return Account{}, err
		}
		for _, typ := range p.LibraryTypes {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO account_library_types (account_id, type) VALUES (?, ?)`, accountID, typ); err != nil {
				return Account{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return Account{}, err
	}
	return s.AccountByID(ctx, accountID)
}

// CreateSession stores a signed-in session (tokenHash = auth.HashToken(cookie))
// and records it as the account's last sign-in, in one transaction. The
// session is created only while the account's password is still passwordHash,
// the one the sign-in was checked against: a sign-in that checked the old
// password while a reset replaced it gets ErrPasswordChanged instead of a
// session that would outlive the reset. A blocked account gets ErrBlocked,
// also when it was blocked while the sign-in was under way.
func (s *Store) CreateSession(ctx context.Context, tokenHash string, accountID int64, passwordHash string, now, expires time.Time) error {
	return s.createSession(ctx, tokenHash, accountID, passwordHash, nil, now, expires)
}

// CreateDeviceSession is CreateSession for an app: the session is the same
// kind, with the name of the device it signed in on.
func (s *Store) CreateDeviceSession(ctx context.Context, tokenHash string, accountID int64, passwordHash, device string, now, expires time.Time) error {
	return s.createSession(ctx, tokenHash, accountID, passwordHash, &device, now, expires)
}

func (s *Store) createSession(ctx context.Context, tokenHash string, accountID int64, passwordHash string, device *string, now, expires time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (id, account_id, created_at, expires_at, device)
		SELECT ?, id, ?, ?, ? FROM accounts WHERE id = ? AND password_hash = ? AND blocked_at IS NULL`,
		tokenHash, formatTime(now), formatTime(expires), device, accountID, passwordHash)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		var blocked bool
		if err := tx.QueryRowContext(ctx, `SELECT blocked_at IS NOT NULL FROM accounts WHERE id = ?`, accountID).Scan(&blocked); err == nil && blocked {
			return ErrBlocked
		}
		return ErrPasswordChanged
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET last_sign_in_at = ? WHERE id = ?`, formatTime(now), accountID); err != nil {
		return err
	}
	return tx.Commit()
}

// AccountBySession returns the account of a live session, or ErrNotFound when
// the session does not exist or has expired. The account is read fresh, so
// a changed role applies at once. A blocked account has no session (blocking
// deletes them), and one that somehow remained is not accepted.
func (s *Store) AccountBySession(ctx context.Context, tokenHash string, now time.Time) (Account, error) {
	return scanAccount(s.db.QueryRowContext(ctx, `
		SELECT `+accountColumns+`
		FROM sessions s JOIN accounts u ON u.id = s.account_id
		WHERE s.id = ? AND s.expires_at > ? AND u.blocked_at IS NULL`, tokenHash, formatTime(now)))
}

// DeleteSession signs a session out. Deleting a missing session is not an error.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, tokenHash)
	return err
}

// DeleteExpiredSessions removes sessions that ended at or before now.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, formatTime(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ChangePassword replaces the password of an account the user is signed in
// to: in one transaction the password becomes newHash, but only while it is
// still oldHash (the one the request checked), and every other session of the
// account is deleted, and so is its password reset link; the session
// keepSession (its token's hash) stays, and access tokens are left alone. Nothing is changed when the password changed
// meanwhile (a reset, another change: ErrPasswordChanged) or the session that
// asked is no longer live (signed out, the account blocked: ErrNotFound).
func (s *Store) ChangePassword(ctx context.Context, accountID int64, oldHash, newHash, keepSession string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The UPDATE comes first: the write lock is taken at once (see UpsertTitle).
	res, err := tx.ExecContext(ctx, `
		UPDATE accounts SET password_hash = ?
		WHERE id = ? AND password_hash = ? AND blocked_at IS NULL
			AND EXISTS (SELECT 1 FROM sessions WHERE id = ? AND account_id = accounts.id AND expires_at > ?)`,
		newHash, accountID, oldHash, keepSession, formatTime(now))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		var live bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM sessions s JOIN accounts u ON u.id = s.account_id
				WHERE s.id = ? AND s.account_id = ? AND s.expires_at > ? AND u.blocked_at IS NULL)`,
			keepSession, accountID, formatTime(now)).Scan(&live); err != nil {
			return err
		}
		if !live {
			return ErrNotFound
		}
		return ErrPasswordChanged
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id = ? AND id <> ?`, accountID, keepSession); err != nil {
		return err
	}
	// A reset link the administrator made earlier would set a password over
	// the one just chosen: it stops working.
	if _, err := tx.ExecContext(ctx, `DELETE FROM password_resets WHERE account_id = ?`, accountID); err != nil {
		return err
	}
	return tx.Commit()
}
