package repository

import (
	"testing"
)

func TestSQLStorageImplementsRepository(t *testing.T) {
	var _ Repository = (*SQLStorage)(nil)
}
