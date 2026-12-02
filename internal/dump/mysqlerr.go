// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"errors"

	"github.com/go-sql-driver/mysql"

	"github.com/stefanpejcic/gavran/internal/query"
)

func asMySQL(err error) *query.Error {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return &query.Error{Number: me.Number, Message: me.Message}
	}
	return nil
}
