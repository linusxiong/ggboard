package sqltime

import (
	"time"

	"gorm.io/gorm"
)

func recent(tx *gorm.DB, since time.Time) {
	tx.Where("created_at > ?", since.Format(time.RFC3339)) // want sqltime
	day := since.Format("2006-01-02")
	tx.Table("stat_users").Where("record_at = ?", day).Update("seen_at", since.UTC().String()) // want sqltime sqltime

	tx.Where("created_at > ?", since)
	tx.Where("trade_no LIKE ?", day+"%")
}
