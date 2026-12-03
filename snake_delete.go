package snake

import (
	"fmt"
	"strings"
)

type DeleteSnake struct {
	table      string
	where      map[string]interface{}
	lastSql    string
	lastParams []interface{}
	isBuild    bool
	maxRows    int64
	allowAll   bool
	buildErr   error
}

func NewDeleteSnake() *DeleteSnake {
	return &DeleteSnake{}
}

func (p *DeleteSnake) Table(table string) *DeleteSnake {
	p.table = table
	return p
}

func (p *DeleteSnake) Where(where map[string]interface{}) *DeleteSnake {
	p.where = where
	return p
}

// MaxRows limits the number of rows removed by this statement. It generates
// MySQL-style DELETE ... LIMIT syntax, enforced by the database in one statement.
func (p *DeleteSnake) MaxRows(maxRows interface{}) *DeleteSnake {
	value, err := integerValue(maxRows)
	if err != nil {
		p.buildErr = err
		return p
	}
	if value <= 0 {
		p.buildErr = fmt.Errorf("delete row limit must be greater than zero")
		return p
	}
	p.maxRows = value
	p.buildErr = nil
	return p
}

// AllowAllRows explicitly permits a full-table delete. MaxRows is also required
// so an accidental call cannot remove an unbounded number of rows.
func (p *DeleteSnake) AllowAllRows() *DeleteSnake {
	p.allowAll = true
	return p
}

// BuildSql preserves the original fluent API. New code can use BuildSqlE to
// handle invalid builder state without a panic.
func (p *DeleteSnake) BuildSql() *DeleteSnake {
	del, err := p.BuildSqlE()
	if err != nil {
		panic(err)
	}
	return del
}

// BuildSqlE builds the DELETE statement and returns validation errors.
func (p *DeleteSnake) BuildSqlE() (*DeleteSnake, error) {
	p.isBuild = false
	p.lastSql = ""
	p.lastParams = nil
	if p.buildErr != nil {
		return nil, p.buildErr
	}
	if strings.TrimSpace(p.table) == "" {
		return nil, fmt.Errorf("delete table cannot be empty")
	}

	sql := "delete from " + p.table
	if len(p.where) == 0 {
		if !p.allowAll {
			return nil, fmt.Errorf("DELETE requires a WHERE condition; call AllowAllRows explicitly for a full-table delete")
		}
		if p.maxRows <= 0 {
			return nil, fmt.Errorf("full-table DELETE requires MaxRows")
		}
	} else {
		whereSQL, values, err := BuildAndOrWhere(p.where, "and")
		if err != nil {
			return nil, err
		}
		sql += " where " + whereSQL
		p.lastParams = append(p.lastParams, values...)
	}
	if p.maxRows > 0 {
		sql += fmt.Sprintf(" limit %d", p.maxRows)
	}

	p.lastSql = sql
	p.isBuild = true
	return p, nil
}

func (p *DeleteSnake) GetSql() string {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return p.lastSql
}

func (p *DeleteSnake) GetSqlParams() []interface{} {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return append([]interface{}(nil), p.lastParams...)
}
