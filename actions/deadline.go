package actions

// Keep in sync with models.Giveaway.TaskDeadlineUnix. A malformed explicit
// deadline must not silently become a temporary one. strftime reads the stored
// creation instant in UTC, independently of the display zone or server zone.
const taskDeadlineSQL = `CASE WHEN g.deadline_unix IS NOT NULL THEN g.deadline_unix
	WHEN g.ends_at='' THEN CASE
		WHEN g.announced_at<>'' AND g.announced_unix IS NOT NULL
		THEN min(CAST(strftime('%s',g.created_at) AS INTEGER)+259200,g.announced_unix-86400)
		ELSE CAST(strftime('%s',g.created_at) AS INTEGER)+259200 END END`
