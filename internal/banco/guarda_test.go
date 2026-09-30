package banco

import (
	"errors"
	"strings"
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

func TestClassificar_Leitura(t *testing.T) {
	for _, q := range []string{"select 1", "with x as (select 1 a) select * from x", "select * into #t from t"} {
		tipo, err := Classificar(q)
		if err != nil || tipo != Leitura {
			t.Errorf("%q: esperava leitura, veio %v %v", q, tipo, err)
		}
	}
}

func TestClassificar_EscritaPedeConfirmacao(t *testing.T) {
	escritas := []string{
		"update t set a = 1 where id = 2",
		"insert into t (a) values (1)",
		"delete from t where id = 1",
		"merge t using s on t.id = s.id when matched then update set a = s.a;",
		"exec dbo.spAtualizaContrato @id = 1",
		"execute minhaProc 1",
		"minhaProc 1, 2",
		"sp_helptext 'dbo.x'",
		"declare @id int = 1; update t set a = 1 where id = @id",
		"select * into copia from t",
	}
	for _, q := range escritas {
		tipo, err := Classificar(q)
		if err != nil || tipo != Escrita {
			t.Errorf("%q: esperava escrita, veio %v %v", q, tipo, err)
		}
	}
}

func TestClassificar_BloqueiaSempre(t *testing.T) {
	bloqueadas := []string{
		"drop table t",
		"update t set a = 1; drop table t",
		"alter table t add c int",
		"create table t (a int)",
		"truncate table t",
		"xp_cmdshell 'dir'",
		"exec xp_cmdshell 'dir'",
		"exec master..xp_regwrite 'a'",
		"grant select on t to x",
		"begin tran; update t set a = 1; commit",
		"shutdown",
		"select * from openrowset('x','y','z')",
		"dbcc checkdb",
	}
	for _, q := range bloqueadas {
		if tipo, err := Classificar(q); err == nil {
			t.Errorf("%q deveria ser bloqueada, veio %v", q, tipo)
		}
	}
}

func TestClassificar_Vazia(t *testing.T) {
	if _, err := Classificar("-- nada"); !errors.Is(err, ErrVazia) {
		t.Fatalf("esperava ErrVazia, veio %v", err)
	}
}

func TestSemWhere(t *testing.T) {
	casos := map[string]bool{
		"update t set a = 1":                       true,
		"delete from t":                            true,
		"delete t":                                 true,
		"update t set a = 1 where id = 1":          false,
		"delete from t where id = 1":               false,
		"insert into t values (1)":                 false,
		"exec p":                                   false,
		"update t set a = 1 -- where id = 1":       true,
		"update t set a = 1; delete from t":        true,
		"update t set a = 1 where x = 1; delete t": true,
	}
	for q, esperado := range casos {
		if got := SemWhere(q); got != esperado {
			t.Errorf("%q: SemWhere = %v, esperava %v", q, got, esperado)
		}
	}
}

func TestClassificar_BloqueiaSQLDinamicoEProcsDeSistema(t *testing.T) {
	for _, q := range []string{
		"exec('drop table t')",
		"exec (@sql)",
		"execute ('select 1')",
		"exec sp_executesql N'drop table t'",
		"exec sp_MSforeachtable 'drop table ?'",
		"exec sp_addrolemember 'db_owner', 'x'",
		"exec sp_OACreate 'x', @o out",
		"exec sp_configure 'x', 1",
		"exec master.dbo.xp_cmdshell 'dir'",
		"begin transaction; update t set a = 1",
		"save tran x",
	} {
		if tipo, err := Classificar(q); err == nil {
			t.Errorf("%q deveria ser bloqueada, veio %v", q, tipo)
		}
	}
}

func TestClassificar_BeginEndETryPassam(t *testing.T) {
	for _, q := range []string{
		"if exists (select 1 from t) begin update t set a = 1 where id = 1 end",
		"begin try update t set a = 1 where id = 1 end try begin catch select error_message() end catch",
		"exec dbo.spAtualiza @id = 1",
	} {
		if tipo, err := Classificar(q); err != nil || tipo != Escrita {
			t.Errorf("%q: esperava escrita, veio %v %v", q, tipo, err)
		}
	}
}

func TestComandos(t *testing.T) {
	casos := map[string]string{
		"update [dbo].[tblX] set a = 1 where id = 1; delete from dbo.tblY where id = 2": "UPDATE [dbo].[tblX]|DELETE dbo.tblY",
		"insert into tblZ (a) values (1)":                                               "INSERT tblZ",
		"update top (10) tblX set a = 1":                                                "UPDATE tblX",
		"exec dbo.spAtualiza 1":                                                         "EXEC dbo.spAtualiza",
		"spAtualiza 1":                                                                  "EXEC spAtualiza",
		"merge t using s on t.id = s.id when matched then update set a = 1;":            "MERGE t",
	}
	for q, esperado := range casos {
		if got := strings.Join(Comandos(q), "|"); got != esperado {
			t.Errorf("%q: Comandos = %q, esperava %q", q, got, esperado)
		}
	}
}
