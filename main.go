package main

import (
	"github.com/ditrois/giveaway/bootstrap"
	laravel "go.laravel.com"
)

func main() { laravel.Run(bootstrap.Options()) }
