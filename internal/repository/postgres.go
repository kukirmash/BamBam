package repository

import (
	"errors"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ------------------------------------------------------------------------------
// Open открывает подключение к PostgreSQL и отключает вывод SQL с персональными данными.
func Open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		TranslateError: true,
		Logger:         logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, errors.New("cannot connect to local PostgreSQL, check .env and make pg-up")
	}
	return db, nil
}
