# cfgrdr

A tiny CLI that prints the value of a variable from a config file.

It uses [viper](https://github.com/spf13/viper) under the hood, so it reads
any format viper supports: **JSON, TOML, YAML, HCL, INI, env files, Java
properties**. The format is inferred from the file extension, or you can
override it with `-type`.

## Installation

Requires Go 1.27 or later. Install the latest release with:

```console
go install github.com/ppreeper/cfgrdr@latest
```

The binary lands in `$(go env GOPATH)/bin` — make sure that directory is on
your `PATH`.

Or build from source:

```console
git clone https://github.com/ppreeper/cfgrdr
cd cfgrdr
go build -o cfgrdr .
```

> **Note:** `@latest` resolves to the most recent tagged release; until the
> first tag is pushed, build from source instead.

## Usage

```
cfgrdr [flags] <config-file> <key>
cfgrdr -list <config-file>
```

- `<config-file>` — path to the config file
- `<key>` — the variable name; use dot notation for nested values

### Flags

| Flag | Description |
| --- | --- |
| `-type`, `-t` | Config file type (`json`, `toml`, `yaml`, `hcl`, `ini`, `env`, `properties`). Inferred from the extension when omitted. |
| `-list` | Output the entire config instead of a single value. In text mode it lists every key (one per line, sorted); with an `-output` format it emits the whole config in that format. Mutually exclusive with `<key>`. |
| `-output`, `-o` | Output format: `text` (default, human-readable), `json`, `yaml`, or `toml`. `toml` requires a table (map) value. |
| `-pretty` | Pretty-print JSON output (indented). Requires `-output json`. |

### Examples

```console
$ cfgrdr config.yaml server.port
8080

$ cfgrdr config.toml database.host
db.internal

$ cfgrdr .env APP_HOST
localhost

# YAML content in a file with no useful extension
$ cfgrdr -t yaml config.conf greeting
hello

# List all available variables
$ cfgrdr -list config.yaml
database.host
database.port
server.replicas

# JSON output (compact by default)
$ cfgrdr -o json config.yaml database
{"host":"db.internal","port":5432}

# Pretty-printed JSON for human reading
$ cfgrdr -o json -pretty config.yaml database
{
  "host": "db.internal",
  "port": 5432
}

# Combine -list with -o json to output the whole config as JSON —
# this effectively converts any input format (YAML, TOML, INI, …) to JSON
$ cfgrdr -list -o json config.yaml
{"database":{"host":"db.internal","port":5432},"server":{"replicas":3}}

$ cfgrdr -list -o json -pretty config.yaml
{
  "database": {
    "host": "db.internal",
    "port": 5432
  },
  "server": {
    "replicas": 3
  }
}

# -list works with -o yaml and -o toml too — the whole config is emitted in
# that format, converting between formats (YAML ⇄ TOML, INI → YAML, …)
$ cfgrdr -list -o yaml config.yaml
database:
    host: db.internal
    port: 5432
server:
    replicas: 3

$ cfgrdr -list -o toml config.yaml
[database]
host = 'db.internal'
port = 5432

[server]
replicas = 3

# Single values can be re-encoded as well (toml requires a map value)
$ cfgrdr -o yaml config.yaml database
host: db.internal
port: 5432
```

In the default `text` mode, scalar values are printed as-is; maps and lists
are printed as indented JSON:

```console
$ cfgrdr config.yaml ports
[
  80,
  443
]
```

> **Note:** HCL (v1) blocks are decoded by viper as lists of maps, so fetch a
> block whole (`cfgrdr config.hcl service`) rather than traversing into it.

## Test

```console
go test ./...
```