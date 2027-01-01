package actions

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

const DateTime = "2006-01-02T15:04"
const PageSize = models.PageSize

var (
	ErrDuplicateSource = errors.New("Tautan sumber ini sudah digunakan pada program lain.")
	ErrStale           = errors.New("Program ini berubah saat Anda mengeditnya. Buka versi terbaru sebelum menyimpan lagi.")
	ErrTaxonomy        = errors.New("Kategori atau label yang dipilih sudah tidak tersedia.")
	instagramPath      = regexp.MustCompile(`^/(p|reel|reels|tv)/([A-Za-z0-9_-]{4,32})/?$`)
)

type Input struct {
	Title               string   `json:"title"`
	Organizer           string   `json:"organizer"`
	SourceURL           string   `json:"source_url"`
	Platform            string   `json:"platform"`
	Status              string   `json:"status"`
	Category            string   `json:"category"`
	Labels              []string `json:"labels"`
	Summary             string   `json:"summary"`
	Prizes              string   `json:"prizes"`
	PrizeValue          string   `json:"prize_value"`
	EstimatedPrizeIDR   string   `json:"estimated_prize_idr"`
	RequiredFollowCount string   `json:"required_follow_count"`
	WinnerCount         string   `json:"winner_count"`
	Eligibility         string   `json:"eligibility"`
	Region              string   `json:"region"`
	EntrySteps          string   `json:"entry_steps"`
	TaskEffort          string   `json:"task_effort"`
	StartsAt            string   `json:"starts_at"`
	EndsAt              string   `json:"ends_at"`
	AnnouncedAt         string   `json:"announced_at"`
	TimeZone            string   `json:"time_zone"`
	RulesURL            string   `json:"rules_url"`
	ResultsURL          string   `json:"results_url"`
	WinnerDetails       string   `json:"winner_details"`
	Notes               string   `json:"notes"`
	Revision            int64    `json:"revision"`
}

func Validate(input Input) (models.Giveaway, []int64, []string) {
	var problems []string
	field := func(value, name string, max int, required bool) string {
		value = strings.TrimSpace(value)
		if required && value == "" {
			problems = append(problems, name+" wajib diisi.")
		}
		if utf8.RuneCountInString(value) > max {
			problems = append(problems, fmt.Sprintf("%s maksimal %d karakter.", name, max))
		}
		return value
	}
	link := func(value, name string, required bool) string {
		value = field(value, name, 2048, required)
		if value == "" {
			return ""
		}
		normalized, err := NormalizeURL(value)
		if err != nil {
			problems = append(problems, name+" harus berupa tautan HTTP atau HTTPS yang valid tanpa informasi login.")
		}
		return normalized
	}
	g := models.Giveaway{
		Title: field(input.Title, "Judul", 160, true), Organizer: field(input.Organizer, "Penyelenggara", 160, false),
		SourceURL: link(input.SourceURL, "Tautan sumber", true), Platform: input.Platform, Status: input.Status, Revision: input.Revision,
		Summary: field(input.Summary, "Ringkasan", 4000, false), Prizes: field(input.Prizes, "Hadiah", 6000, false),
		PrizeValue: field(input.PrizeValue, "Nilai hadiah", 100, false), Eligibility: field(input.Eligibility, "Syarat peserta", 6000, false),
		Region: field(input.Region, "Wilayah", 160, false), EntrySteps: field(input.EntrySteps, "Cara ikut", 8000, false), TaskEffort: input.TaskEffort,
		RulesURL: link(input.RulesURL, "Tautan aturan", false), ResultsURL: link(input.ResultsURL, "Tautan hasil", false),
		WinnerDetails: field(input.WinnerDetails, "Rincian pemenang", 4000, false), Notes: field(input.Notes, "Catatan internal", 8000, false),
		StartsAt: input.StartsAt, EndsAt: input.EndsAt, AnnouncedAt: input.AnnouncedAt, TimeZone: strings.TrimSpace(input.TimeZone),
	}
	if !HasOption(models.Platforms(), g.Platform) {
		problems = append(problems, "Pilih platform.")
	}
	if !HasOption(models.Statuses(), g.Status) {
		problems = append(problems, "Pilih status.")
	}
	if !HasOption(models.TaskEfforts(), g.TaskEffort) {
		problems = append(problems, "Pilih jenis tugas yang tersedia.")
	}
	if input.Category != "" {
		id, err := strconv.ParseInt(input.Category, 10, 64)
		if err != nil || id < 1 {
			problems = append(problems, "Pilih kategori yang tersedia.")
		} else {
			g.CategoryID = &id
		}
	}
	if input.WinnerCount != "" {
		count, err := strconv.ParseInt(strings.TrimSpace(input.WinnerCount), 10, 64)
		if err != nil || count < 1 || count > 1000000 {
			problems = append(problems, "Jumlah pemenang harus berupa bilangan bulat dari 1 hingga 1.000.000.")
		} else {
			g.WinnerCount = &count
		}
	}
	optionalInteger := func(raw, name string, min, max int64) *int64 {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < min || n > max {
			problems = append(problems, fmt.Sprintf("%s harus berupa bilangan bulat dari %d hingga %d.", name, min, max))
			return nil
		}
		return &n
	}
	g.EstimatedPrizeIDR = optionalInteger(input.EstimatedPrizeIDR, "Estimasi total hadiah (rupiah)", 1, models.MaxPrizeIDR)
	g.RequiredFollowCount = optionalInteger(input.RequiredFollowCount, "Total follow yang diperlukan", 0, 10000)

	if g.TimeZone == "" {
		g.TimeZone = "Asia/Jakarta"
	}
	loc, err := time.LoadLocation(g.TimeZone)
	if err != nil || len(g.TimeZone) > 64 || g.TimeZone == "Local" || !zoneName(g.TimeZone) {
		problems = append(problems, "Gunakan zona waktu IANA, misalnya Asia/Jakarta, Asia/Makassar, atau UTC.")
	} else {
		parse := func(value, name string) time.Time {
			if value == "" {
				return time.Time{}
			}
			t, err := time.ParseInLocation(DateTime, value, loc)
			if err != nil || t.Format(DateTime) != value || t.Year() < 1900 || t.Year() > 9999 {
				problems = append(problems, name+" harus berupa tanggal dan waktu setempat yang valid.")
				return time.Time{}
			}
			return t
		}
		start, end, announced := parse(g.StartsAt, "Waktu mulai"), parse(g.EndsAt, "Batas waktu"), parse(g.AnnouncedAt, "Waktu pengumuman")
		if !start.IsZero() {
			unix := start.Unix()
			g.StartsUnix = &unix
		}
		if !end.IsZero() {
			unix := end.Unix()
			g.DeadlineUnix = &unix
		}
		if !start.IsZero() && !end.IsZero() && end.Before(start) {
			problems = append(problems, "Batas waktu tidak boleh mendahului waktu mulai.")
		}
		if !end.IsZero() && !announced.IsZero() && announced.Before(end) {
			problems = append(problems, "Pengumuman tidak boleh mendahului batas waktu.")
		}
	}
	var labelIDs []int64
	if len(input.Labels) > 20 {
		problems = append(problems, "Pilih maksimal 20 label.")
	} else {
		seen := make(map[int64]bool)
		for _, label := range input.Labels {
			id, err := strconv.ParseInt(label, 10, 64)
			if err != nil || id < 1 {
				problems = append(problems, "Pilih label yang tersedia.")
				break
			}
			if !seen[id] {
				labelIDs = append(labelIDs, id)
				seen[id] = true
			}
		}
	}
	return g, labelIDs, problems
}

func zoneName(name string) bool {
	return name == "UTC" || (strings.Contains(name, "/") && !strings.HasPrefix(name, "/") && !strings.Contains(name, ".."))
}

func HasOption(options []models.Option, value string) bool {
	for _, option := range options {
		if option.Value == value {
			return true
		}
	}
	return false
}

func NormalizeURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(raw, "\r\n\t\\") {
		return "", errors.New("invalid web link")
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment, u.RawFragment = "", ""
	if u.Host == "instagram.com" || u.Host == "www.instagram.com" || u.Host == "m.instagram.com" {
		if match := instagramPath.FindStringSubmatch(u.EscapedPath()); match != nil {
			kind := match[1]
			if kind == "reels" {
				kind = "reel"
			}
			return "https://www.instagram.com/" + kind + "/" + match[2] + "/", nil
		}
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

type Filters struct {
	Q        string `json:"q"`
	Status   string `json:"status"`
	Platform string `json:"platform"`
	Category int64  `json:"category"`
	Label    int64  `json:"label"`
	Page     int    `json:"page"`
}

func List(ctx context.Context, f Filters) ([]models.Giveaway, int, error) {
	where := []string{"g.deleted_at IS NULL"}
	var args []any
	if f.Status != "" {
		where = append(where, "g.status = ?")
		args = append(args, f.Status)
	} else {
		where = append(where, "g.status != 'archived'")
	}
	if f.Platform != "" {
		where = append(where, "g.platform = ?")
		args = append(args, f.Platform)
	}
	if f.Category != 0 {
		where = append(where, "g.category_id = ?")
		args = append(args, f.Category)
	}
	if f.Label != 0 {
		where = append(where, "EXISTS (SELECT 1 FROM giveaway_labels l WHERE l.giveaway_id = g.id AND l.label_id = ?)")
		args = append(args, f.Label)
	}
	if f.Q != "" {
		q := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Q) + "%"
		where = append(where, `(g.title LIKE ? ESCAPE '\' OR g.organizer LIKE ? ESCAPE '\' OR g.prizes LIKE ? ESCAPE '\' OR g.source_url LIKE ? ESCAPE '\' OR g.summary LIKE ? ESCAPE '\')`)
		args = append(args, q, q, q, q, q)
	}
	predicate := strings.Join(where, " AND ")
	total, err := db.SelectOne[int](ctx, "SELECT count(*) FROM giveaways g WHERE "+predicate, args...)
	if err != nil {
		return nil, 0, err
	}
	now := date.Now(ctx).Unix()
	args = append(args, now, now, PageSize, (models.ClampPage(f.Page, total)-1)*PageSize)
	rows, err := db.Select[models.Giveaway](ctx, `SELECT g.id,g.title,g.organizer,g.source_url,g.platform,g.status,g.ends_at,g.time_zone,g.prizes,g.created_at,g.deadline_unix,g.announced_at,g.announced_unix,g.temporary_deadline_base_unix,
		coalesce(c.name,'') AS category FROM giveaways g LEFT JOIN categories c ON c.id = g.category_id WHERE `+predicate+
		` ORDER BY CASE WHEN g.status IN ('open','upcoming') AND (`+taskDeadlineSQL+`) >= ? THEN 0 ELSE 1 END,
		CASE WHEN g.status IN ('open','upcoming') AND (`+taskDeadlineSQL+`) >= ? THEN (`+taskDeadlineSQL+`) END ASC, g.updated_at DESC, g.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	if err := loadLabels(ctx, rows); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func Find(ctx context.Context, id int64) (models.Giveaway, error) {
	g, err := db.SelectOne[models.Giveaway](ctx, `SELECT g.*, coalesce(c.name,'') AS category
		FROM giveaways g LEFT JOIN categories c ON c.id=g.category_id WHERE g.id=? AND g.deleted_at IS NULL`, id)
	if err != nil {
		return g, err
	}
	rows := []models.Giveaway{g}
	err = loadLabels(ctx, rows)
	return rows[0], err
}

func loadLabels(ctx context.Context, rows []models.Giveaway) error {
	if len(rows) == 0 {
		return nil
	}
	ids, indexes := make([]int64, 0, len(rows)), make(map[int64]int, len(rows))
	for i, row := range rows {
		ids = append(ids, row.ID)
		indexes[row.ID] = i
	}
	type label struct {
		GiveawayID, ID int64
		Name           string
	}
	labels, err := db.Table("giveaway_labels AS gl").Join("labels AS l", "l.id", "=", "gl.label_id").
		WhereIn("gl.giveaway_id", ids).Select("gl.giveaway_id", "l.id", "l.name").OrderBy("l.name_key").Get[label](ctx)
	if err != nil {
		return err
	}
	for _, l := range labels {
		i := indexes[l.GiveawayID]
		rows[i].Labels = append(rows[i].Labels, models.Taxon{ID: l.ID, Name: l.Name})
	}
	return nil
}

func Save(ctx context.Context, g models.Giveaway, labelIDs []int64) (int64, error) {
	announced, err := models.ParseAnnouncement(g.AnnouncedAt, g.TimeZone, g.DeadlineUnix)
	if err != nil {
		return 0, err
	}
	var id = g.ID
	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx).UTC()
		args := []any{g.Title, g.Organizer, g.SourceURL, g.Platform, g.Status, g.CategoryID, g.Summary, g.Prizes, g.PrizeValue, g.WinnerCount, g.EstimatedPrizeIDR, g.RequiredFollowCount,
			g.Eligibility, g.Region, g.EntrySteps, g.TaskEffort, g.StartsAt, g.EndsAt, g.AnnouncedAt, announced, g.TimeZone, g.StartsUnix, g.DeadlineUnix, g.RulesURL, g.ResultsURL, g.WinnerDetails, g.Notes, now}
		if id == 0 {
			result, err := db.Exec(ctx, `INSERT INTO giveaways (title,organizer,source_url,platform,status,category_id,summary,prizes,prize_value,winner_count,estimated_prize_idr,required_follow_count,
				eligibility,region,entry_steps,task_effort,starts_at,ends_at,announced_at,announced_unix,time_zone,starts_unix,deadline_unix,rules_url,results_url,winner_details,notes,updated_at,created_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, append(args, now)...)
			if err != nil {
				return err
			}
			id, err = result.LastInsertId()
			if err != nil {
				return err
			}
		} else {
			// A direct catalogue edit of the evidence/winners needs a fresh review.
			// Keep the notes and previous checker, and never carry forward a verified loss/win.
			if _, err := db.Exec(ctx, `UPDATE giveaway_results SET state='pending',team_outcome='unknown'
				WHERE giveaway_id=? AND EXISTS(SELECT 1 FROM giveaways WHERE id=? AND (results_url<>? OR winner_details<>?))`, id, id, g.ResultsURL, g.WinnerDetails); err != nil {
				return err
			}
			result, err := db.Exec(ctx, `UPDATE giveaways SET title=?,organizer=?,source_url=?,platform=?,status=?,category_id=?,summary=?,prizes=?,prize_value=?,winner_count=?,estimated_prize_idr=?,required_follow_count=?,
				eligibility=?,region=?,entry_steps=?,task_effort=?,starts_at=?,ends_at=?,announced_at=?,announced_unix=?,time_zone=?,starts_unix=?,deadline_unix=?,rules_url=?,results_url=?,winner_details=?,notes=?,updated_at=?,
				revision=revision+1 WHERE id=? AND revision=? AND deleted_at IS NULL`, append(args, id, g.Revision)...)
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if count != 1 {
				return ErrStale
			}
			if _, err := db.Exec(ctx, `DELETE FROM giveaway_labels WHERE giveaway_id=?`, id); err != nil {
				return err
			}
		}
		for _, label := range labelIDs {
			if _, err := db.Exec(ctx, `INSERT INTO giveaway_labels(giveaway_id,label_id) VALUES (?,?)`, id, label); err != nil {
				return err
			}
		}
		return nil
	})
	switch db.FailureOf(err) {
	case db.UniqueViolation:
		return 0, ErrDuplicateSource
	case db.ForeignKeyViolation:
		return 0, ErrTaxonomy
	}
	return id, err
}
