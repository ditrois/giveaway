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
	ErrAccountEffort    = errors.New("Pilih jenis tugas yang tersedia untuk dikecualikan.")
)

func SocialAccounts(ctx context.Context, member string) ([]models.SocialAccount, error) {
	accounts, err := db.Select[models.SocialAccount](ctx, `SELECT id,platform,handle,archived_at FROM social_accounts
		WHERE member=? ORDER BY archived_at IS NOT NULL, platform, handle_key, id`, member)
	if err != nil || len(accounts) == 0 {
		return accounts, err
	}
	type exclusion struct {
		AccountID  int64
		TaskEffort string
	}
	exclusions, err := db.Select[exclusion](ctx, `SELECT e.account_id,e.task_effort FROM account_task_exclusions e
		JOIN social_accounts a ON a.id=e.account_id WHERE a.member=?`, member)
	if err != nil {
		return nil, err
	}
	selected := make(map[int64]map[string]bool)
	for _, item := range exclusions {
		if selected[item.AccountID] == nil {
			selected[item.AccountID] = make(map[string]bool)
		}
		selected[item.AccountID][item.TaskEffort] = true
	}
	for i := range accounts {
		accounts[i].ExcludedEfforts = selected[accounts[i].ID]
	}
	return accounts, nil
}

func SetAccountTaskExclusions(ctx context.Context, member string, id int64, efforts []string) error {
	options := models.TaskEfforts()
	selected := make(map[string]bool)
	for _, effort := range efforts {
		if !HasOption(options, effort) {
			return ErrAccountEffort
		}
		selected[effort] = true
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		owned, err := db.Table("social_accounts").WhereEq("id", id).WhereEq("member", member).WhereNull("archived_at").Exists(ctx)
		if err != nil {
			return err
		}
		if !owned {
			return ErrAccountNotFound
		}
		if _, err := db.Exec(ctx, `DELETE FROM account_task_exclusions WHERE account_id=?`, id); err != nil {
			return err
		}
		for _, option := range options {
			if selected[option.Value] {
				if _, err := db.Exec(ctx, `INSERT INTO account_task_exclusions(account_id,task_effort) VALUES (?,?)`, id, option.Value); err != nil {
					return err
				}
			}
		}
		return nil
	})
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
