// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gorm

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	sdk "gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestRoutingReusesPoolWithoutConnecting(t *testing.T) {
	pool := new(sql.DB)
	session := &sdk.DB{Config: &sdk.Config{}}
	// A nil dialector would panic if initialization opened another connection.
	if err := (existingPool{pool: pool}).Initialize(session); err != nil || session.ConnPool != pool {
		t.Fatal("unexpected connection pool", err)
	}
}

func TestSessionLoggingAndMapperFailures(t *testing.T) {
	base := ormLogger(logger.Silent)
	verbose := base.LogMode(logger.Info)
	if verbose == base || base.LogMode(logger.Silent) != base {
		t.Fatal("shared log level")
	}
	for _, l := range []logger.Interface{base, verbose} {
		l.Info(t.Context(), "test %d", 1)
		l.Warn(t.Context(), "warning")
		l.Error(t.Context(), "failure")
		for _, err := range []error{nil, errors.New("test")} {
			l.Trace(t.Context(), time.Now(), func() (string, int64) { t.Fatal("SQL was evaluated"); return "", 0 }, err)
		}
	}
	if Must(7, nil) != 7 {
		t.Fatal("mapper lost result")
	}
	fail := errors.New("mapper")
	defer func() {
		if recover() != fail {
			t.Error("mapper lost error")
		}
	}()
	Must(0, fail)
}
