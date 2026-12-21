# esque

esque is a terminal program that backs up SQLite databases to S3-compatible storage, encrypted with AES-256. One binary handles several projects, each with its own database, passphrase and bucket, and a restore runs SQLite's integrity check before it writes the file.

## Requirements

- Go 1.27.4 or later, to build or install.
- An S3-compatible bucket and an access key for each project.
- No `sqlite3` or `openssl` binary. esque copies a live database with SQLite's backup call, which includes data still in the `-wal` file.

## Install

```bash
go install github.com/petrusjohannesmaas/esque@latest
```

## Usage

```bash
esque
```

esque takes no flags. Press `a` on the projects screen to add a project, then type a name, the directory that holds the database and a passphrase. esque finds SQLite files in the directory by their file header. Instead of typing the directory, press ctrl+o to browse to it: enter opens a folder, backspace goes to the parent, `.` shows hidden folders, `s` selects the folder and esc goes back. A typed path may start with `~/` or be relative. Open a project with enter to reach these actions:

| Command | Description |
| --- | --- |
| Back up | Snapshots the database, encrypts it and uploads `<name>.sqlite.enc`. It refuses a name that already exists. |
| List backups | Lists backups under the prefix, newest first. |
| Restore | Downloads a backup, decrypts it, checks its integrity and writes `<name>.sqlite` to a folder. It never overwrites a file. |
| S3 setup | Sets the endpoint, region, bucket, prefix and keys. Ctrl+T tests the connection. |
| Reveal passphrase | Shows the passphrase until the next key press. |
| Rename | Renames the project. |
| Remove | Forgets the project. The database and the backups stay. |

The passphrase cannot change after you add a project. A backup uses the format of `openssl enc -aes-256-cbc -salt -pbkdf2 -iter 100000`, so openssl can restore one without esque:

```bash
openssl enc -d -aes-256-cbc -salt -pbkdf2 -iter 100000 \
  -in blog-2026-11-25_14-30-00.sqlite.enc -out blog-2026-11-25_14-30-00.sqlite
```

## Configuration

esque stores projects in `~/.config/esque/config.json`, or in `$XDG_CONFIG_HOME/esque/config.json` when that variable is set. The file has mode 0600 and holds passphrases and S3 secret keys in plain text. Keep it out of backups and version control.

| Key or variable | Description | Default |
| --- | --- | --- |
| `name` | Project name: letters, digits, `-`, `_` and `.` | None |
| `dir` | Directory that holds the database | None |
| `db` | Database file name in `dir` | None |
| `passphrase` | Encryption passphrase | None |
| `s3.endpoint` | S3 endpoint URL | https when the scheme is missing |
| `s3.region` | S3 region | None |
| `s3.bucket` | Bucket name | None |
| `s3.prefix` | Key prefix for backups | Empty |
| `s3.access_key_id` | Access key ID | None |
| `s3.secret_key` | Secret key | None |
| `XDG_CONFIG_HOME` | Base folder for the config file | `~/.config` |
| `NO_COLOR` | Turns colour off when set | Unset |

## Build and test

```bash
go build -o esque .
go vet ./...
go test ./...
```

## Licence

GPL-3.0. See [LICENSE](LICENSE).
