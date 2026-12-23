package actions

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

var ErrTaxonName = errors.New("Enter a name between 1 and 50 characters.")
var ErrDuplicateTaxon = errors.New("That name is already in use.")

type Taxonomy struct{ Categories, Labels []models.Taxon }

func Taxa(ctx context.Context) (Taxonomy, error) {
	categories, err := db.Table("categories").Select("id", "name").OrderBy("name_key").Get[models.Taxon](ctx)
	if err != nil {
		return Taxonomy{}, err
	}
	labels, err := db.Table("labels").Select("id", "name").OrderBy("name_key").Get[models.Taxon](ctx)
	return Taxonomy{Categories: categories, Labels: labels}, err
}

func SaveTaxon(ctx context.Context, kind string, id int64, name string) error {
	if kind != "categories" && kind != "labels" {
		return ErrTaxonomy
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > 50 {
		return ErrTaxonName
	}
	values := db.Values{"name": name, "name_key": strings.ToLower(name)}
	table := db.Table(kind)
	var err error
	if id == 0 {
		err = table.Insert(ctx, values)
	} else {
		var count int64
		count, err = table.WhereEq("id", id).Update(ctx, values)
		if err == nil && count == 0 {
			return ErrTaxonomy
		}
	}
	if db.FailureOf(err) == db.UniqueViolation {
		return ErrDuplicateTaxon
	}
	return err
}
