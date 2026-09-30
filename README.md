# sonda

Runs validation `SELECT`s against SQL Server from the terminal, plus the
occasional `INSERT`, `UPDATE` or procedure call after you confirm it. Use it
when you only need to check or fix something quickly and don't want to open SSMS. The palette
is Kanagawa, the same one torre and agentdeck use.

```
 sonda · ● prod_LampDB(leitura) 10.0.0.10:1433
╭ CONEXÕES 3 ──────────────╮╭ QUERY ──────────────────────────────────╮
│ ● prod_LampDB(leitura)   ││  1 select top 5 * from tblContrato      │
│ ○ prod_LampDB(app)       ││  2                                      │
│ ✖ dev_LampDB(leitura)    ││  3 select count(*) from tblBoleto       │
╰──────────────────────────╯╰─────────────────────────────────────────╯
╭ RESULTADO  5 linhas · 3 colunas · 461ms  [1,1] ───────────────────╮
│    │ ContratoId │ CliNome          │ Criado                       │
│ ───┼────────────┼──────────────────┼──────────────────────────────│
│  1 │ 2596404    │ Fulano de Tal    │ 2026-09-30 08:02:09.943      │
╰───────────────────────────────────────────────────────────────────╯
```

## Install

```sh
make install        # builds to ~/.local/bin/sonda
sonda config        # writes ~/.config/sonda/config.json (0600) with an example
```

## Quick start

1. `make install`, then `sonda config`. Edit `~/.config/sonda/config.json`
   with your servers, databases and users (see [Configuration](#configuration)).
2. Run `sonda`. The left panel lists every connection. Move with `j`/`k` and
   press `enter` on one. sonda tests the login (● ok, ✖ failed) and moves the
   cursor to the editor.
3. Type a query and press `F5` to run the whole editor. With several queries
   separated by blank lines, put the cursor in one and press `ctrl+r` to run
   only that block.
4. `tab` jumps to the result. Move with `hjkl`, press `enter` to see a full
   value, and `y` / `Y` / `c` to copy a cell / row / everything as TSV (it
   pastes straight into Excel).
5. To change data, type the `UPDATE`, `INSERT` or `exec dbo.suaProc ...` and
   press `F5`. Read the confirmation box, check the connection in it, and press
   `s` (see [Reads and writes](#reads-and-writes)).
6. `esc` cancels a running query. `ctrl+c` quits.

## Configuration

`~/.config/sonda/config.json` stays on your machine. It must be `chmod 600`,
because sonda refuses to open a file with passwords that anyone else can read.

```json
{
  "limite_linhas": 1000,
  "timeout_segundos": 30,
  "servidores": [
    {
      "nome": "prod",
      "host": "10.0.0.10",
      "porta": 1433,
      "instancia": "",
      "trust_server_certificate": true,
      "bancos": ["LampDB", "LampLogDB"],
      "usuarios": [
        { "nome": "usuario.leitura", "senha": "..." },
        { "nome": "outro.usuario", "senha_env": "SONDA_PROD_OUTRO" }
      ]
    }
  ]
}
```

Every combination of database × user becomes one entry in the list, named
`servidor_banco(usuario)`. The example above gives four entries.
`senha_env` reads the password from an environment variable, so it never
has to be written to disk.

## Reads and writes

sonda sorts every query into one of three groups before it reaches the database.

- **Reads** (`SELECT`, `WITH`, `DECLARE`, `SET`, `IF`) run straight away inside a
  transaction that is always rolled back. `SELECT ... INTO` counts as a read only
  when the target is a `#temporaria` table.
- **Writes** (`INSERT`, `UPDATE`, `DELETE`, `MERGE`, `EXEC` or a bare procedure
  name) stop at a confirmation box. The box shows the connection, the query
  (long lines wrap, so nothing hides past the edge) and a list of every write
  command in the batch, such as `UPDATE tblX · EXEC dbo.spY`. `s` runs it, and
  `n` or `esc` cancel. When an `UPDATE` or `DELETE` has no `WHERE`, the box
  warns in red and only `S` (shift+s) confirms. `enter` does nothing in the
  box, so a reflex `F5` + `enter` cannot write anything.
- Once confirmed, the batch runs in one transaction and commits only if every
  statement succeeds. An error, a timeout or `esc` while it runs rolls the whole
  batch back. The result panel shows `commit feito` with the row count and any
  result sets a procedure returned. The count is exact only for plain DML.
  `SET NOCOUNT ON` hides it, and statements with `OUTPUT` are left out.
- **Always blocked**, confirmation or not: DDL (`CREATE`, `ALTER`, `DROP`,
  `TRUNCATE`), permissions, `BACKUP`/`RESTORE`, `DBCC`, `OPENROWSET` and
  friends, and transaction control (`BEGIN TRAN`, `COMMIT`, `ROLLBACK`), because
  sonda owns the transaction. Dynamic SQL (`EXEC('...')`, `EXEC(@sql)`,
  `sp_executesql`) is blocked, since the check can't see inside the string.
  So are system procedures that touch logins, permissions or schema, or that
  run arbitrary text: `xp_*`, `sp_OA*`, `sp_MSforeach*`, `sp_add*`, `sp_drop*`,
  `sp_configure` and `sp_rename`. `IF ... BEGIN ... END` and `BEGIN TRY` are fine.

The check skips comments, strings and `[identifiers]`, so a column called
`[Update]` is fine. For writes it guards against accidents, not against a
determined user: a procedure you call can do anything its login is allowed
to do. The real limit is the database user, so use a read-only login for
work that should only read.

Result sets stop at `limite_linhas` rows, and queries are cancelled after
`timeout_segundos` (for a write, that means rollback).

## Keys

| where | key | action |
|---|---|---|
| anywhere | `tab` / `shift+tab` | switch panel |
| | `F5` | run the whole editor |
| | `ctrl+r` | run the block under the cursor (blocks are separated by a blank line) |
| | `esc` | cancel the running query |
| | `ctrl+c` | quit |
| connections | `j`/`k`, `enter` | move / use this connection (also tests the login) |
| | `t` | test the login |
| | `r` | reload the schema used by autocomplete |
| editor | `ctrl+p` / `ctrl+n` | query history (`~/.local/state/sonda/historico.json`) |
| | `ctrl+l` | clear the editor |
| | `ctrl+y` / `alt+y` | copy the block under the cursor / the whole editor (no line numbers or borders) |
| | `ctrl+space` | open suggestions (they also open by themselves while you type) |
| write confirmation | `s` (`S` when there is no `WHERE`) | run and commit |
| | `n` / `esc` | cancel, nothing is sent |
| suggestions | `tab` / `↑↓` / `esc` | accept / choose / close |
| result | `hjkl`, `g`/`G`, `0`/`$`, `pgup`/`pgdn` | move between cells |
| | `enter` | show the full cell value |
| | `y` / `Y` / `c` | copy the cell / the row / the whole result as TSV |
| | `[` / `]` | switch result set |

## Autocomplete

When you pick a connection, sonda reads `INFORMATION_SCHEMA.COLUMNS` in the
background and caches it for the session. The title bar shows
`schema N tabelas` once it is ready.

- After `from`/`join`, it suggests tables. Tables outside `dbo` come with their schema.
- After `alias.` or `tabela.`, it suggests that table's columns. The alias is read
  from the `FROM`/`JOIN` of the block under the cursor.
- Anywhere else, it suggests columns of the tables the query already uses, plus SQL keywords.
- Matches that start with what you typed come first, then matches that only contain it.
  So `contr` finds `tblContrato`.

On WSL, copying goes through `clip.exe`. Elsewhere it uses OSC 52.

## Tests

`go test ./...` covers everything on sqlite. The write path that reads
go-mssqldb's messages (rows affected, procedure result sets) needs a real
SQL Server:

```sh
docker run -d --rm --name sonda-mssql -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD='Sonda#Teste123' \
  -p 14339:1433 mcr.microsoft.com/mssql/server:2022-latest
SONDA_TESTE_HOST=localhost SONDA_TESTE_PORTA=14339 SONDA_TESTE_SENHA='Sonda#Teste123' \
  go test -tags integracao ./internal/banco/
```
