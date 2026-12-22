package gormembedded

import "gorm.io/gorm"

type base struct{ ID uint64 }

type Base struct{ ID uint64 }

type label string

type hidden struct {
	base
	Name string
}

type visible struct {
	Base
	Name string
}

func load(tx *gorm.DB) {
	var one hidden
	tx.First(&one) // want gormembedded
	var many []*hidden
	tx.Find(&many) // want gormembedded
	var inline struct {
		base
		N int
	}
	tx.Table("users").Scan(&inline) // want gormembedded

	var ok visible
	tx.First(&ok)
	var named struct {
		label
		N int
	}
	tx.Table("users").Scan(&named)
	var n int64
	tx.Table("users").Scan(&n)
}
