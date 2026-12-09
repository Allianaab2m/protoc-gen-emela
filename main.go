// protoc-gen-emela is a protoc / buf plugin that generates Emela code from Protocol Buffers.
//
// It reads a CodeGeneratorRequest from stdin and writes a CodeGeneratorResponse to stdout.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v":
			fmt.Println("protoc-gen-emela", version())
			return
		}
		fmt.Fprintln(os.Stderr, "protoc-gen-emela is a protoc plugin: run it from buf or protoc, not by hand")
		os.Exit(2)
	}
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "protoc-gen-emela:", err)
		os.Exit(1)
	}
}

func run(r io.Reader, w io.Writer) error {
	in, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	req := &pluginpb.CodeGeneratorRequest{}
	if err := proto.Unmarshal(in, req); err != nil {
		return fmt.Errorf("reading the request: %w", err)
	}
	out, err := proto.Marshal(generate(req))
	if err != nil {
		return err
	}
	_, err = w.Write(out)
	return err
}

// buildVersion is set with `-ldflags "-X main.buildVersion=..."` by builds that have no module
// version, such as Nix.
var buildVersion string

// version is the version this binary was built from: as `go install ...@v0.1.0` records it, or
// buildVersion.
func version() string {
	if buildVersion != "" {
		return buildVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
