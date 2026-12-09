package ui

import (
	"context"
	"strings"
	"unicode/utf8"
)

type accountKey struct{}

// WithSidebar gives the pages of a request the operator's login once setup is done, so they show
// the sidebar with the account button; until then the setup page is a wizard of its own.
func WithSidebar(ctx context.Context, account string) context.Context {
	return context.WithValue(ctx, accountKey{}, account)
}

func account(ctx context.Context) string {
	name, _ := ctx.Value(accountKey{}).(string)
	return name
}

func sidebarShown(ctx context.Context) bool {
	return account(ctx) != ""
}

// Initial is the first letter of a login, uppercased, for its avatar.
func Initial(login string) string {
	first, _ := utf8.DecodeRuneInString(login)
	if first == utf8.RuneError {
		return ""
	}
	return strings.ToUpper(string(first))
}
