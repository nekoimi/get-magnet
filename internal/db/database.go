package db

import (
	"errors"
	"os"

	_ "github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/db/table"
	"github.com/nekoimi/get-magnet/internal/pkg/util"
	"xorm.io/xorm"
)

var engine *xorm.Engine

func Instance() *xorm.Engine { return engine }

// Keep the original administrator table and password format. Legacy download
// migrations must never run as a side effect of starting the collector.
func Open(dsn string) (*xorm.Engine, error) {
	e, err := xorm.NewEngine("postgres", dsn)
	if err != nil {
		return nil, err
	}
	e.SetMaxOpenConns(8)
	if err = initAdmin(e); err != nil {
		e.Close()
		return nil, err
	}
	engine = e
	return e, nil
}

func initAdmin(e *xorm.Engine) error {
	if err := e.Ping(); err != nil {
		return err
	}
	var schema string
	if err := e.DB().DB.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		return err
	}
	e.SetSchema(schema)
	exists, err := e.IsTableExist(new(table.Admin))
	if err != nil {
		return err
	}
	if !exists {
		if err = e.CreateTables(new(table.Admin)); err != nil {
			return err
		}
	}
	ok, err := e.Exist(new(table.Admin))
	if err != nil || ok {
		return err
	}
	pw := os.Getenv("GET_MAGNET_ADMIN_PASSWORD")
	if pw == "" {
		pw = os.Getenv("SCRAPIO_ADMIN_PASSWORD")
	}
	if pw == "" {
		return errors.New("首次启动请设置 GET_MAGNET_ADMIN_PASSWORD")
	}
	hash, err := util.BcryptEncode(util.Sha256Encode(pw))
	if err != nil {
		return err
	}
	_, err = e.InsertOne(&table.Admin{Username: "admin", Password: hash})
	return err
}
