package gormreuse

import "gorm.io/gorm"

type user struct{ ID uint64 }

func load(tx *gorm.DB, a, b uint64) {
	var u user
	tx.First(&u, a)
	tx.First(&u, b) // want gormreuse

	var chained user
	tx.Where("id = ?", a).First(&chained)
	tx.Where("id = ?", b).First(&chained) // want gormreuse

	var again user
	tx.First(&again, a)
	tx.Model(&user{}).Where("id = ?", a).Update("id", a)
	tx.First(&again, a) // the same row, read again

	var reset user
	tx.First(&reset, a)
	reset = user{}
	tx.First(&reset, b)

	var list []user
	tx.Where("id > ?", a).Find(&list)
	tx.Where("id > ?", b).Find(&list)
}
