package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

const (
	EmailIssuer      = "email"
	EmailCodeMinutes = 10
	EmailCodeTries   = 5

	emailCodesPerHour = 5
	emailCodesPerDay  = 20
	// emailCodesDailyTotal bounds what a flood of sign-in requests can cost.
	emailCodesDailyTotal = 1000
)

var (
	ErrEmailCodeWait    = errors.New("a code was sent less than a minute ago")
	ErrEmailCodeLimit   = errors.New("too many codes")
	ErrEmailCodeWrong   = errors.New("wrong code")
	ErrEmailCodeExpired = errors.New("code expired")
)

// Identity is one way a person signs in: a provider account or a mailbox.
type Identity struct{ Issuer, Subject string }

// EmailCode is a sign-in waiting for its code. Link is the provider account to
// add once the code proves the mailbox.
type EmailCode struct {
	Email    string
	ReturnTo string
	Link     Identity
	Name     string
}

func (d *DB) SaveEmailCode(ctx context.Context, stateHash, codeHash string, e EmailCode) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('email-codes'))`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM owner_email_codes WHERE created_at <= NOW()-INTERVAL '24 hours'`); err != nil {
			return err
		}
		var minute, hour, day, total int
		err := tx.QueryRow(ctx, `
SELECT COUNT(*) FILTER (WHERE email=$1 AND created_at > NOW()-INTERVAL '1 minute'),
       COUNT(*) FILTER (WHERE email=$1 AND created_at > NOW()-INTERVAL '1 hour'),
       COUNT(*) FILTER (WHERE email=$1),
       COUNT(*)
FROM owner_email_codes`, e.Email).Scan(&minute, &hour, &day, &total)
		if err != nil {
			return err
		}
		if hour >= emailCodesPerHour || day >= emailCodesPerDay || total >= emailCodesDailyTotal {
			return ErrEmailCodeLimit
		}
		if minute > 0 {
			return ErrEmailCodeWait
		}
		_, err = tx.Exec(ctx, `
INSERT INTO owner_email_codes(state_hash, code_hash, email, return_to, link_issuer, link_subject, link_name, expires_at)
VALUES($1, $2, $3, $4, $5, $6, $7, NOW() + $8 * INTERVAL '1 minute')`,
			stateHash, codeHash, e.Email, e.ReturnTo, e.Link.Issuer, e.Link.Subject, e.Name, EmailCodeMinutes)
		return err
	})
}

// ForgetEmailCode drops a code that never reached the person.
func (d *DB) ForgetEmailCode(ctx context.Context, stateHash string) error {
	_, err := d.Pool.Exec(ctx, `DELETE FROM owner_email_codes WHERE state_hash=$1`, stateHash)
	return err
}

const emailCodeCols = `email, return_to, link_issuer, link_subject, link_name`

func (e *EmailCode) dest() []any {
	return []any{&e.Email, &e.ReturnTo, &e.Link.Issuer, &e.Link.Subject, &e.Name}
}

// PendingEmailCode returns an unused sign-in, also after its code expired, so
// that the person can ask for a new one.
func (d *DB) PendingEmailCode(ctx context.Context, stateHash string) (EmailCode, error) {
	var e EmailCode
	err := d.Pool.QueryRow(ctx, `SELECT `+emailCodeCols+`
FROM owner_email_codes WHERE state_hash=$1 AND used_at IS NULL`, stateHash).Scan(e.dest()...)
	return e, err
}

// UseEmailCode counts one try and uses the code up when it is right.
func (d *DB) UseEmailCode(ctx context.Context, stateHash, codeHash string) (EmailCode, error) {
	var e EmailCode
	var right bool
	err := d.Pool.QueryRow(ctx, `
UPDATE owner_email_codes SET tries=tries+1, used_at=CASE WHEN code_hash=$2 THEN NOW() END
WHERE state_hash=$1 AND used_at IS NULL AND expires_at>NOW() AND tries<$3
RETURNING code_hash=$2, `+emailCodeCols, stateHash, codeHash, EmailCodeTries).Scan(append([]any{&right}, e.dest()...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrEmailCodeExpired
	}
	if err == nil && !right {
		return e, ErrEmailCodeWrong
	}
	return e, err
}

const identityOwner = `
SELECT id::text FROM owners WHERE issuer=$1 AND subject=$2
UNION ALL
SELECT owner_id::text FROM owner_identities WHERE issuer=$1 AND subject=$2
LIMIT 1`

// ProvenIdentity reports whether this identity was added to an account by
// someone who proved the mailbox.
func (d *DB) ProvenIdentity(ctx context.Context, id Identity) (bool, error) {
	var proven bool
	err := d.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM owner_identities WHERE issuer=$1 AND subject=$2)`, id.Issuer, id.Subject).Scan(&proven)
	return proven, err
}

// signInOwner finds or creates the owner row a person signs in to. A proven
// mailbox opens the account that already uses the address.
func signInOwner(ctx context.Context, tx pgx.Tx, o Owner) (id string, created bool, err error) {
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('sign-in:' || $1))`, o.Email); err != nil {
		return "", false, err
	}
	err = tx.QueryRow(ctx, identityOwner, o.Issuer, o.Subject).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) && o.MailboxProven {
		err = tx.QueryRow(ctx, `
SELECT id::text FROM owners o
WHERE lower(email)=$1 AND account_id IS NULL AND `+claimedOwner+`
  AND issuer NOT IN ('https://offer-rails.agent','orp-federated') AND issuer NOT LIKE 'claimed:%'
ORDER BY (site_id IS NOT NULL OR maker_id IS NOT NULL) DESC, id
LIMIT 1`, o.Email).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT id::text FROM owners o WHERE issuer=$1 AND subject=$2
AND NOT EXISTS(SELECT 1 FROM owner_identities i WHERE i.owner_id=o.id)`, o.Link.Issuer, o.Link.Subject).Scan(&id)
		}
		if err == nil {
			err = adoptAccount(ctx, tx, id, Identity{Issuer: o.Issuer, Subject: o.Subject})
		}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return id, false, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO owners(issuer,subject,email,name) VALUES($1,$2,$3,COALESCE(NULLIF($4,''),split_part($3,'@',1)))
ON CONFLICT(issuer,subject) DO UPDATE SET email=EXCLUDED.email
RETURNING id::text, xmax=0`, o.Issuer, o.Subject, o.Email, o.Name).Scan(&id, &created)
	if err == nil && o.MailboxProven {
		err = addIdentity(ctx, tx, id, Identity{Issuer: o.Issuer, Subject: o.Subject})
	}
	return id, created, err
}

// adoptAccount adds the first proven identity and ends sessions that were
// started without that proof.
func adoptAccount(ctx context.Context, tx pgx.Tx, ownerID string, id Identity) error {
	if _, err := tx.Exec(ctx, `DELETE FROM owner_sessions WHERE owner_id=$1
AND NOT EXISTS(SELECT 1 FROM owner_identities WHERE owner_id=$1)`, ownerID); err != nil {
		return err
	}
	return addIdentity(ctx, tx, ownerID, id)
}

func addIdentity(ctx context.Context, tx pgx.Tx, ownerID string, id Identity) error {
	_, err := tx.Exec(ctx, `INSERT INTO owner_identities(issuer,subject,owner_id) VALUES($1,$2,$3)
ON CONFLICT DO NOTHING`, id.Issuer, id.Subject, ownerID)
	return err
}
