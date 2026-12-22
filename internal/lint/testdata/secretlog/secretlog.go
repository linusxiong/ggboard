package secretlog

import (
	"fmt"
	"log/slog"

	"github.com/linusxiong/ggboard/internal/model"
)

func warn(u *model.User) error {
	slog.Warn("duplicate account", "user_id", u.ID, "token", u.Token) // want secretlog
	return fmt.Errorf("user %d: bad uuid %q", u.ID, u.UUID)           // want secretlog
}
