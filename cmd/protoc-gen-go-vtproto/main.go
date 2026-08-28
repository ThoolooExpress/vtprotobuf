package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	_ "github.com/planetscale/vtprotobuf/features/clone"
	_ "github.com/planetscale/vtprotobuf/features/equal"
	_ "github.com/planetscale/vtprotobuf/features/grpc"
	_ "github.com/planetscale/vtprotobuf/features/marshal"
	_ "github.com/planetscale/vtprotobuf/features/pool"
	_ "github.com/planetscale/vtprotobuf/features/size"
	_ "github.com/planetscale/vtprotobuf/features/unmarshal"
	"github.com/planetscale/vtprotobuf/generator"

	"google.golang.org/protobuf/compiler/protogen"
)

func main() {
	var cfg generator.Config
	var features string
	var localPackages stringSlice
	var localPackageFiles stringSlice
	var f flag.FlagSet

	f.BoolVar(&cfg.AllowEmpty, "allow-empty", false, "allow generation of empty files")
	cfg.Poolable = generator.NewObjectSet()
	cfg.PoolableExclude = generator.NewObjectSet()
	cfg.IgnoreUnknownFields = generator.NewObjectSet()
	f.Var(&cfg.Poolable, "pool", "use memory pooling for this object")
	f.Var(&cfg.PoolableExclude, "pool-exclude", "do not use memory pooling for this object")
	f.Var(&cfg.IgnoreUnknownFields, "ignoreUnknownFields", "ignore unknown fields instead of saving them")
	f.BoolVar(&cfg.Wrap, "wrap", false, "generate wrapper types")
	f.StringVar(&features, "features", "all", "list of features to generate (separated by '+')")
	f.StringVar(&cfg.BuildTag, "buildTag", "", "the go:build tag to set on generated files")
	f.Var(&localPackages, "local-package", "protobuf package treated as local regardless of file_to_generate; repeatable")
	f.Var(&localPackageFiles, "local-package-file", "file listing local packages (one per line, '#' comments); repeatable")

	protogen.Options{ParamFunc: f.Set}.Run(func(plugin *protogen.Plugin) error {
		pkgs := append(stringSlice(nil), localPackages...)
		for _, path := range localPackageFiles {
			names, err := readLocalPackageFile(path)
			if err != nil {
				return fmt.Errorf("--local-package-file=%s: %w", path, err)
			}
			pkgs = append(pkgs, names...)
		}
		cfg.LocalPackages = pkgs
		gen, err := generator.NewGenerator(plugin, strings.Split(features, "+"), &cfg)
		if err != nil {
			return err
		}
		gen.Generate()
		return nil
	})
}

// stringSlice is a repeatable flag.Value that accumulates each Set call.
type stringSlice []string

func (s *stringSlice) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// readLocalPackageFile parses a local-package-file: one package name per line,
// with blank lines and lines whose first non-space char is '#' ignored.
func readLocalPackageFile(path string) ([]string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()

	var names []string
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		names = append(names, line)
	}
	return names, sc.Err()
}
