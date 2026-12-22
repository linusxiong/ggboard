package batchsize

import (
	"testing"

	"gorm.io/gorm"
)

func TestSeed(t *testing.T) {
	var tx *gorm.DB
	if tx != nil {
		tx.CreateInBatches(&[]row{}, 500) // a test may insert any way it likes
	}
}
