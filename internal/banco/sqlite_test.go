package banco

import "database/sql"

func openSQLite(caminho string) (*sql.DB, error) {
	return sql.Open("sqlite", caminho)
}
