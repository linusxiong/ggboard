package batchsize

import (
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/db"
)

type row struct{ ID, A, B uint64 }

func insert(tx *gorm.DB, rows []row) {
	const perStatement = 500
	tx.CreateInBatches(&rows, 500)          // want batchsize
	tx.CreateInBatches(&rows, perStatement) // want batchsize

	size := db.BatchRows(tx, 3)
	tx.CreateInBatches(&rows, size)
	tx.CreateInBatches(&rows, db.BatchRows(tx, 3))
	db.CreateBatched(tx, &rows)
}
