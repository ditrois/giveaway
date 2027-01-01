package actions

// Keep in sync with models.Giveaway.TaskDeadlineUnix. A malformed explicit
// deadline must not silently become a temporary one. strftime reads the stored
// creation instant (or an explicitly requested fixed refresh) in UTC,
// independently of the display zone or server zone. Ordinary edits never reset it.
const temporaryDeadlineBaseSQL = `coalesce(g.temporary_deadline_base_unix,CAST(strftime('%s',g.created_at) AS INTEGER))`

const taskDeadlineSQL = `CASE WHEN g.deadline_unix IS NOT NULL THEN g.deadline_unix
	WHEN g.ends_at='' THEN CASE
		WHEN g.announced_at<>'' AND g.announced_unix IS NOT NULL
		THEN min(` + temporaryDeadlineBaseSQL + `+259200,g.announced_unix-86400)
		ELSE ` + temporaryDeadlineBaseSQL + `+259200 END END`
