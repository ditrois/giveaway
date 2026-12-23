package migrations

import (
	"context"

	"go.laravel.com/db"
)

func translateCategories(ctx context.Context) error {
	for _, name := range [][2]string{
		{"Cash & vouchers", "Uang tunai dan voucer"}, {"Electronics", "Elektronik"},
		{"Fashion & beauty", "Mode dan kecantikan"}, {"Food & drink", "Makanan dan minuman"},
		{"Home & lifestyle", "Rumah dan gaya hidup"}, {"Travel & experiences", "Wisata dan pengalaman"},
		{"Other", "Lainnya"},
	} {
		if _, err := db.Exec(ctx, `UPDATE categories SET name=?, name_key=lower(?) WHERE name=?
			AND NOT EXISTS (SELECT 1 FROM categories WHERE name_key=lower(?))`, name[1], name[1], name[0], name[1]); err != nil {
			return err
		}
	}
	return nil
}
