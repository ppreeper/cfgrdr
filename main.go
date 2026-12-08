// Command cfgrdr prints the value of a variable from a config file.
//
// The config file may be in any format supported by
// github.com/spf13/viper (JSON, TOML, YAML, HCL, INI, env, Java properties).
// The format is inferred from the file extension unless -type is given.
// With -list, it outputs the entire config instead of a single value:
// every key in text mode, or the config in the requested output format
// (json, yaml, toml).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"

	hclcodec "github.com/go-viper/encoding/hcl"
	inicodec "github.com/go-viper/encoding/ini"
	propscodec "github.com/go-viper/encoding/javaproperties"
	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/viper"
	"go.yaml.in/yaml/v3"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses args, reads the config file and prints the value stored under
// the requested key. It returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cfgrdr", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var configType string
	fs.StringVar(&configType, "type", "", "config file type (json, toml, yaml, hcl, tfvars, ini, env, properties); inferred from the file extension when empty")
	fs.StringVar(&configType, "t", "", "shorthand for -type")

	var listKeys bool
	fs.BoolVar(&listKeys, "list", false, "output the entire config instead of one value: lists every key in text mode, emits the config in the -output format otherwise (mutually exclusive with <key>)")

	var outputFormat string
	fs.StringVar(&outputFormat, "output", "text", "output format: text (default, human-readable), json, yaml, or toml")
	fs.StringVar(&outputFormat, "o", "text", "shorthand for -output")

	var pretty bool
	fs.BoolVar(&pretty, "pretty", false, "pretty-print JSON output (requires -output json)")

	fs.Usage = func() {
		fmt.Fprintf(stderr, `cfgrdr prints the value of a variable from a config file.

Usage:
  cfgrdr [flags] <config-file> <key>
  cfgrdr -list <config-file>

The file type is inferred from the extension; use -type to override it.
Nested values are addressed with dot notation, e.g. database.host.

Flags:
`)
		fs.PrintDefaults()
		fmt.Fprintf(stderr, `
Examples:
  cfgrdr config.yaml server.port
  cfgrdr -t yaml secret.yml db.url
  cfgrdr -list config.yaml
  cfgrdr -list -o json config.yaml
  cfgrdr -list -o yaml config.toml
  cfgrdr -list -o toml config.ini
  cfgrdr -o json -pretty config.yaml server
  cfgrdr .env APP_HOST
`)
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	switch outputFormat {
	case "text", "json", "yaml", "toml":
	default:
		fmt.Fprintf(stderr, "error: invalid -output %q (valid formats: text, json, yaml, toml)\n", outputFormat)
		fs.Usage()
		return 2
	}
	if pretty && outputFormat != "json" {
		fmt.Fprintln(stderr, "error: -pretty requires -output json")
		fs.Usage()
		return 2
	}

	if listKeys {
		if fs.NArg() != 1 {
			fmt.Fprintln(stderr, "error: -list requires exactly one argument, <config-file>, and is mutually exclusive with <key>")
			fs.Usage()
			return 2
		}
	} else if fs.NArg() != 2 {
		fmt.Fprintln(stderr, "error: exactly two arguments are required: <config-file> <key>")
		fs.Usage()
		return 2
	}
	configFile := fs.Arg(0)

	v, err := newViper()
	if err != nil {
		fmt.Fprintf(stderr, "cfgrdr: %v\n", err)
		return 1
	}
	v.SetConfigFile(configFile)
	if configType != "" {
		v.SetConfigType(configType)
	}
	if err := v.ReadInConfig(); err != nil {
		fmt.Fprintf(stderr, "cfgrdr: %v\n", err)
		return 1
	}

	if listKeys {
		if outputFormat != "text" {
			return writeOutput(stdout, stderr, outputFormat, v.AllSettings(), pretty)
		}
		keys := v.AllKeys()
		slices.Sort(keys)
		for _, key := range keys {
			fmt.Fprintln(stdout, key)
		}
		return 0
	}

	key := fs.Arg(1)
	value := v.Get(key)
	if value == nil {
		fmt.Fprintf(stderr, "cfgrdr: %s: no value for key %q\n", configFile, key)
		return 1
	}

	if outputFormat != "text" {
		return writeOutput(stdout, stderr, outputFormat, value, pretty)
	}
	printValue(stdout, value)
	return 0
}

// newViper returns a viper instance that can read every format viper
// supports. Since v1.20, viper only bundles JSON, TOML, YAML and dotenv;
// the codecs for HCL, INI and Java properties live in
// github.com/go-viper/encoding and must be registered explicitly.
func newViper() (*viper.Viper, error) {
	registry := viper.NewCodecRegistry()
	for _, format := range []string{"hcl", "tfvars"} {
		if err := registry.RegisterCodec(format, hclcodec.Codec{}); err != nil {
			return nil, fmt.Errorf("registering %s codec: %w", format, err)
		}
	}
	if err := registry.RegisterCodec("ini", inicodec.Codec{}); err != nil {
		return nil, fmt.Errorf("registering ini codec: %w", err)
	}
	for _, format := range []string{"properties", "props", "prop"} {
		if err := registry.RegisterCodec(format, &propscodec.Codec{}); err != nil {
			return nil, fmt.Errorf("registering %s codec: %w", format, err)
		}
	}
	return viper.NewWithOptions(viper.WithCodecRegistry(registry)), nil
}

// writeOutput encodes value in the requested format (json, yaml, toml) and
// writes it to stdout followed by a single newline. It returns the exit
// code.
func writeOutput(stdout, stderr io.Writer, format string, value any, pretty bool) int {
	var b []byte
	var err error
	switch format {
	case "json":
		b, err = marshalJSON(value, pretty)
	case "yaml":
		b, err = yaml.Marshal(value)
	case "toml":
		// TOML's top level is a table, so only map values can be encoded.
		table, ok := value.(map[string]any)
		if !ok {
			fmt.Fprintf(stderr, "cfgrdr: -output toml requires a table (map) value, got %T\n", value)
			return 1
		}
		b, err = toml.Marshal(table)
	}
	if err != nil {
		fmt.Fprintf(stderr, "cfgrdr: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, strings.TrimSuffix(string(b), "\n"))
	return 0
}

func marshalJSON(value any, pretty bool) ([]byte, error) {
	if pretty {
		return json.MarshalIndent(value, "", "  ")
	}
	return json.Marshal(value)
}

// printValue prints scalars as-is and complex values (maps, slices) as
// indented JSON.
func printValue(w io.Writer, value any) {
	switch reflect.ValueOf(value).Kind() {
	case reflect.Map, reflect.Slice, reflect.Array:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		if err := enc.Encode(value); err == nil {
			return
		}
	}
	fmt.Fprintln(w, value)
}