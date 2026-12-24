package actions

import (
	"context"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

// These narrow writes retain rules, dates, labels, and every completion record.
// HTTP callers must pass through RequireJyo and supply the displayed revision.
func ClassifyGiveaway(ctx context.Context, id, revision int64, effort string, category *int64) error {
	result, err := db.Exec(ctx, `UPDATE giveaways SET task_effort=?,category_id=?,updated_at=?,revision=revision+1
		WHERE id=? AND revision=? AND deleted_at IS NULL`, effort, category, date.Now(ctx).UTC(), id, revision)
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return ErrTaxonomy
	}
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return ErrStale
	}
	return err
}

func SoftDeleteGiveaway(ctx context.Context, id, revision int64) error {
	return changeDeleted(ctx, id, revision, false)
}

func RestoreGiveaway(ctx context.Context, id, revision int64) error {
	return changeDeleted(ctx, id, revision, true)
}

func changeDeleted(ctx context.Context, id, revision int64, restore bool) error {
	var deletedAt any = date.Now(ctx).Unix()
	condition := "deleted_at IS NULL"
	if restore {
		deletedAt, condition = nil, "deleted_at IS NOT NULL"
	}
	result, err := db.Exec(ctx, `UPDATE giveaways SET deleted_at=?,updated_at=?,revision=revision+1
		WHERE id=? AND revision=? AND `+condition, deletedAt, date.Now(ctx).UTC(), id, revision)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return ErrStale
	}
	return err
}

func ListDeletedGiveaways(ctx context.Context, page int) ([]models.Giveaway, int, error) {
	total, err := db.SelectOne[int](ctx, `SELECT count(*) FROM giveaways WHERE deleted_at IS NOT NULL`)
	if err != nil {
		return nil, 0, err
	}
	rows, err := db.Select[models.Giveaway](ctx, `SELECT g.id,g.title,g.organizer,g.status,g.revision,g.deleted_at
		FROM giveaways g WHERE g.deleted_at IS NOT NULL ORDER BY g.deleted_at DESC,g.id DESC LIMIT ? OFFSET ?`, PageSize, (models.ClampPage(page, total)-1)*PageSize)
	return rows, total, err
}
