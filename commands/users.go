package commands

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
)

type CreateUser struct{}

func (*CreateUser) Name() string { return "user:create" }
func (*CreateUser) Description() string {
	return "Create a trusted workspace user (password prompted privately)"
}
func (*CreateUser) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "User email address", Required: true}}
}

func (*CreateUser) Run(ctx context.Context, c *console.Console) error {
	email := strings.ToLower(strings.TrimSpace(c.Args[0]))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return fmt.Errorf("enter a valid email address")
	}
	name, err := c.Ask(ctx, "Name", console.Required())
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return fmt.Errorf("name must be between 1 and 120 bytes")
	}
	password, err := c.Secret(ctx, "Password (12–72 bytes)", console.Required())
	if err != nil {
		return err
	}
	if len(password) < 12 || len(password) > 72 {
		return fmt.Errorf("password must be between 12 and 72 bytes")
	}
	confirmation, err := c.Secret(ctx, "Confirm password", console.Required())
	if err != nil {
		return err
	}
	if password != confirmation {
		return fmt.Errorf("passwords do not match")
	}
	digest, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	_, err = db.Exec(ctx, `INSERT INTO users (name,email,password,created_at,updated_at) VALUES (?,?,?,?,?)`, name, email, digest, now, now)
	if db.FailureOf(err) == db.UniqueViolation {
		return fmt.Errorf("this account already exists and was not changed")
	}
	if err != nil {
		return err
	}
	c.Success("Workspace user created.")
	return nil
}
