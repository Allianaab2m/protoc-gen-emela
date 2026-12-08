import { runNodeJs } from "@bufbuild/protoplugin";
import { generate } from "./generate.ts";

runNodeJs({
  name: "protoc-gen-emela",
  version: "v0.1.0",
  run: generate,
});
