package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

var Views, _ = fs.Sub(files, "views")

//go:embed app.css
var CSS string

//go:embed tasks.js
var TasksJS string
