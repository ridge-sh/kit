# kit

Small Go library shared by applications built with [ridge](https://github.com/ridge-sh/ridge).
It holds the generic parts of an app (database, HTTP middleware, config loading),
so generated projects contain only their own code.

```bash
go get github.com/ridge-sh/kit
```

## Packages

| Package | What it does |
|---|---|
| `dbx` | PostgreSQL connection pool (`Connect`) and embedded goose migrations (`Migrator`: up, down, version, status) |
| `httpx` | Router-independent middleware (`Logger` with request filters, `Recover`) and `/healthz` + `/readyz` endpoints |
| `logx` | Builds a `slog` logger from text settings (level, `text` or `json` format) |
| `pwhash` | Argon2id password hashing with rehash detection |
| `dotenv` | Loads `.env` files without overriding variables that are already set |
| `slicex` | Slice helpers such as `Map` |

## Status

Pre-1.0. The API may change between minor versions.

## License

MIT
