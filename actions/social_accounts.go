package actions

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var (
	ErrAccountPlatform  = errors.New("Pilih platform media sosial yang tersedia.")
	ErrAccountHandle    = errors.New("Masukkan nama pengguna, bukan tautan. Gunakan 1–64 karakter: huruf, angka, titik, garis bawah, atau tanda hubung.")
	ErrAccountDuplicate = errors.New("Akun ini sudah terdaftar di platform tersebut. Jika diarsipkan, aktifkan kembali dari daftar akun.")
	ErrAccountNotFound  = errors.New("Akun media sosial tidak ditemukan.")
)

func SocialAccounts(ctx context.Context, member string) ([]models.SocialAccount, error) {
	return db.Select[models.SocialAccount](ctx, `SELECT id,platform,handle,archived_at FROM social_accounts
		WHERE member=? ORDER BY archived_at IS NOT NULL, platform, handle_key, id`, member)
}

func CreateSocialAccount(ctx context.Context, member, platform, handle string) error {
	if !HasOption(models.SocialPlatforms(), platform) {
		return ErrAccountPlatform
	}
	handle, err := normalizeHandle(handle)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO social_accounts(member,platform,handle,handle_key) VALUES (?,?,?,?)`, member, platform, handle, strings.ToLower(handle))
	if db.FailureOf(err) == db.UniqueViolation {
		return ErrAccountDuplicate
	}
	return err
}

func RenameSocialAccount(ctx context.Context, member string, id int64, handle string) error {
	handle, err := normalizeHandle(handle)
	if err != nil {
		return err
	}
	result, err := db.Exec(ctx, `UPDATE social_accounts SET handle=?, handle_key=? WHERE id=? AND member=? AND archived_at IS NULL`, handle, strings.ToLower(handle), id, member)
	if db.FailureOf(err) == db.UniqueViolation {
		return ErrAccountDuplicate
	}
	return accountUpdated(result, err)
}

func SetSocialAccountArchived(ctx context.Context, member string, id int64, archived bool) error {
	var archivedAt *int64
	if archived {
		now := date.Now(ctx).Unix()
		archivedAt = &now
	}
	result, err := db.Exec(ctx, `UPDATE social_accounts SET archived_at=? WHERE id=? AND member=?`, archivedAt, id, member)
	return accountUpdated(result, err)
}

func accountUpdated(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrAccountNotFound
	}
	return nil
}

func normalizeHandle(value string) (string, error) {
	value = strings.TrimPrefix(strings.TrimSpace(value), "@")
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > 64 || value == "" {
		return "", ErrAccountHandle
	}
	hasLetterOrNumber := false
	for _, c := range value {
		switch {
		case unicode.IsLetter(c) || unicode.IsNumber(c):
			hasLetterOrNumber = true
		case unicode.IsMark(c) || c == '.' || c == '_' || c == '-':
		default:
			return "", ErrAccountHandle
		}
	}
	if !hasLetterOrNumber {
		return "", ErrAccountHandle
	}
	return value, nil
}
