package seeders

import (
	"context"
	"errors"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	laravel "go.laravel.com"
)

var All = []laravel.Seeder{{Name: "instagram-sources", Run: instagramSources}}

func instagramSources(ctx context.Context) error {
	for _, code := range []string{"DhE5lWxpHf6", "DhNPyLPH7oO", "DgzW0q1kjwg", "Dg8shFvE2_s"} {
		_, err := actions.Save(ctx, models.Giveaway{Title: "Instagram source · " + code, SourceURL: "https://www.instagram.com/p/" + code + "/",
			Platform: "instagram", Status: "draft", TimeZone: "Asia/Jakarta", Notes: "Source link only. Verify the organizer, prizes, entry rules and dates against the original post."}, nil)
		if err != nil && !errors.Is(err, actions.ErrDuplicateSource) {
			return err
		}
	}
	return nil
}
