# sonda

Runs validation `SELECT`s against SQL Server from the terminal. Use it when you
only need to check something quickly and don't want to open SSMS. The palette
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

## Read-only

- Before a query reaches the database, sonda blocks `INSERT`, `UPDATE`,
  `DELETE`, `MERGE`, `EXEC`, DDL, `OPENROWSET` and similar commands. Comments,
  strings and `[identifiers]` are skipped when checking, so a column called
  `[Update]` is fine. `SELECT ... INTO` is allowed only into a `#temporaria`
  table.
- Every query runs inside a transaction that is always rolled back.
- Result sets stop at `limite_linhas` rows, and queries are cancelled after
  `timeout_segundos`.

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
| | `ctrl+space` | open suggestions (they also open by themselves while you type) |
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
