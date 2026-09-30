package banco

import (
	"errors"
	"testing"
)

func TestConferirSomenteLeitura_Aceita(t *testing.T) {
	aceitas := []string{
		"select top 10 * from tblContrato",
		"WITH x AS (SELECT 1 a) SELECT * FROM x",
		"select [Update], [Delete ]]x] from t where obs = 'vou dar DELETE depois'",
		"select \"Insert\" from t",
		"-- drop table t\nselect 1",
		"/* update /* aninhado */ delete */ select 1",
		"select * into #tmp from t; select * from #tmp",
		"declare @id int = 3; select * from t where id = @id",
		"select UpdatedAt, CreatedBy from t",
		"select N'it''s EXEC' as txt",
		"SET NOCOUNT ON; select 1",
		"if exists (select 1 from t) select 2",
		"(select 1)",
		"select 1e5 as x, 0x1F as y",
		"select * from sys.objects where name like 'sp[_]%'",
		"select next_id from t",
	}
	for _, q := range aceitas {
		if err := ConferirSomenteLeitura(q); err != nil {
			t.Errorf("%q deveria passar: %v", q, err)
		}
	}
}

func TestConferirSomenteLeitura_Bloqueia(t *testing.T) {
	bloqueadas := []string{
		"update t set a = 1",
		"select 1; DELETE FROM t",
		"exec sp_who",
		"EXECUTE('select 1')",
		"select * into copia from t",
		"select 1 into",
		"truncate table t",
		"merge t using s on 1=1 when matched then delete;",
		"select * from openrowset('x','y','z')",
		"/* comentario */ drop table t",
		"select 'a' -- ok\n; alter table t add c int",
		"begin tran; select 1; commit",
		"xp_cmdshell 'dir'",
		"sp_MSforeachtable 'select 1'",
		"minhaProcQueEscreve 1, 2",
		"select 1DELETE from t",
		"select 1UPDATE t set x = 1",
		"select 1e5DELETE from t",
		"select * into ##global from t",
		"select next value for seq",
		"writetext t.c @p 'x'",
		"select 1; exec_nada; xp_regwrite 'a'",
	}
	for _, q := range bloqueadas {
		if err := ConferirSomenteLeitura(q); err == nil {
			t.Errorf("%q deveria ser bloqueada", q)
		}
	}
}

func TestConferirSomenteLeitura_Vazia(t *testing.T) {
	for _, q := range []string{"", "   \n", "-- so comentario", "/* nada */"} {
		if err := ConferirSomenteLeitura(q); !errors.Is(err, ErrVazia) {
			t.Errorf("%q: esperava ErrVazia, veio %v", q, err)
		}
	}
}
