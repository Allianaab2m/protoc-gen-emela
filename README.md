# protoc-gen-emela

A protoc / buf plugin that generates [Emela](https://github.com/emela-lang/emela) code from Protocol Buffers: types with ProtoJSON `Encode` and `Decode`, and [Connect](https://connectrpc.com/) clients over JSON.

## Usage

```yaml
# buf.gen.yaml
version: v2
clean: true
inputs:
  - directory: proto
plugins:
  - local: path/to/protoc-gen-emela/bin/protoc-gen-emela
    out: src/pb
    opt: module=Pb
```

`module` is the module path of the output directory: with `out: src/pb`, the modules are `Pb.MenuV1` and so on. Leave it out when `out` is the source root itself.

### With Nix

The flake provides the plugin as a package. Add it to a dev shell and write `local: protoc-gen-emela`:

```nix
inputs.protoc-gen-emela.url = "github:Allianaab2m/protoc-gen-emela";
# in mkShell
packages = [ protoc-gen-emela.packages.${system}.default ];
```

### Without Nix

The plugin runs its TypeScript sources directly on Node.js 22.18 or later. Clone this repository, run `npm install`, and point `local:` at `bin/protoc-gen-emela`. Installing it from npm does not work yet: Node does not strip types under `node_modules`.

## What it generates

For each protobuf package, one module: `menu.v1` becomes `menu_v1.emel` (`MenuV1`).

- A message is a `type` with `derive Eq, Show`, and `Encode` and `Decode` impls in the ProtoJSON format. Field names are written in lowerCamelCase, and both lowerCamelCase and the original names are read. Default values are left out when writing and read when the key is missing.
- An enum is an `enum` with an extra `<Enum>Unrecognized(Int)` variant, because protobuf enums are open. It also gets `<enum>_number`, `<enum>_from_number` and `<enum>_from_name`.
- A `oneof` is an `enum` named `<Message><Oneof>` whose variants are `<Oneof><Field>`, held in an `Option` field.
- A nested message or enum is named by joining the names: `Cancelled.Reason` becomes `CancelledReason`.
- A field named after a reserved word of Emela gets `_` appended (`type_`).

For each service, one module: `menu.v1.MenuService` becomes `menu_v1_menu_service.emel` (`MenuV1MenuService`), with a function per unary method:

```emel
pub fn get_menu(base_url: String, request: MenuV1.GetMenuRequest) -> MenuV1.GetMenuResponse
  fails InvalidUrl | ConnectionFailed | ResponseNotText | ConnectError
  uses { Http }
```

It POSTs the request as JSON to `<base_url>/menu.v1.MenuService/GetMenu`. An error response becomes `ConnectError(code, message)`.

It also writes the runtime modules `PbJson` (`pb_json.emel`) and `PbConnect` (`pb_connect.emel`, only when there is a service).

## Type mapping

| Protobuf | Emela |
|---|---|
| `int32`, `sint32`, `sfixed32` | `Int` |
| `int64`, `sint64`, `sfixed64` | `Int64` (written as a string) |
| `uint32`, `fixed32` | `Int64` (does not fit in `Int`) |
| `double`, `float` | `Float` |
| `bool`, `string`, `bytes` | `Bool`, `String`, `Bytes` (base64) |
| enum | enum |
| message | `Option[T]` |
| `optional T` | `Option[T]` (written even when it is the default value) |
| `repeated T` | `List[T]` |
| `map<string, V>` | `Map[String, V]` |
| `google.protobuf.Timestamp` | `Instant` |

Not supported yet; the plugin stops with an error: `uint64` and `fixed64`, maps with keys other than `string`, `google.protobuf` types other than `Timestamp`, and the binary wire format. Streaming methods are skipped with a comment.

## Development

```
nix develop   # or direnv
npm install
npm run typecheck
npm test      # generates test/fixture/src/pb and runs `emela test` there
```

`npm test` needs `emela` 0.29 on the PATH. The expected JSON in `test/fixture/test` is what protobuf-es (`toJsonString`) writes for the same values, so the tests check that Emela and TypeScript read and write the same JSON.

## License

Apache License 2.0, the same as Emela.
