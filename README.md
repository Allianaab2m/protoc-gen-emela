# protoc-gen-emela

A protoc / buf plugin that generates [Emela](https://github.com/emela-lang/emela) code from Protocol Buffers.

Status: not implemented yet. This README records the scope.

## Scope

The first target is a program written in Emela that talks to a [Connect](https://connectrpc.com/) service over JSON (ProtoJSON). The binary wire format and gRPC are out of scope for now.

What it generates:

- Messages as Emela types, enums as Emela enums, and `oneof` as an enum field
- `Encode` and `Decode` impls in the ProtoJSON format (`Std.Dynamic`). They are written out instead of derived, because ProtoJSON renames fields to lowerCamelCase and writes 64-bit integers as strings
- A Connect client for each service (unary only), on `Std.Http`

Later:

- Services as effects, so that a server is a handler of the generated effect
- The binary wire format

## Type mapping

| Protobuf | Emela |
|---|---|
| `int32`, `sint32`, `sfixed32` | `Int` |
| `int64`, `sint64`, `sfixed64` | `Int64` |
| `uint32` | `Int64` (does not fit in `Int`) |
| `uint64`, `fixed64` | `UInt64` |
| `bool`, `string`, `bytes` | `Bool`, `String`, `Bytes` |
| `double` | `Float` |
| `repeated T` | `List[T]` |
| `map<K, V>` | `Map[K, V]` |
| `optional T`, message fields | `Option[T]` |
| enum | enum with an extra `Unrecognized(Int)` (proto enums are open) |
| `google.protobuf.Timestamp` | `Instant` |
| `google.protobuf.Duration` | `Duration` |

## Implementation

The plugin is written in TypeScript on [`@bufbuild/protoplugin`](https://github.com/bufbuild/protobuf-es/tree/main/packages/protoplugin), so that decoding `CodeGeneratorRequest` is already done. Use it from `buf.gen.yaml`:

```yaml
version: v2
plugins:
  - local: protoc-gen-emela
    out: gen/emela
```

## Development

```
nix develop   # or direnv
```

## License

Apache License 2.0, the same as Emela.
