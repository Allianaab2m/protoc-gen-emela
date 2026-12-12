// Generates Emela modules from a CodeGeneratorRequest.
//
// One Emela module per protobuf package (`menu.v1` becomes `menu_v1.emel`, module `MenuV1`),
// one module per service (`menu_v1_menu_service.emel`), and the runtime modules `PbJson` and
// `PbConnect`. The option `module=Pb` names the module path of the output directory, so that the
// modules import one another as `Pb.MenuV1`.

package main

import (
	"embed"
	"fmt"
	"sort"
	"strings"

	"github.com/Allianaab2m/emelagen-go"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

//go:embed runtime/*.emel
var runtimeFS embed.FS

// generateError is a problem with the input, answered to protoc as the error of the response.
type generateError struct{ msg string }

func (e *generateError) Error() string { return e.msg }

func fail(format string, args ...any) {
	panic(&generateError{fmt.Sprintf(format, args...)})
}

type options struct{ modulePrefix string }

func parseOptions(parameter string) options {
	var o options
	for _, pair := range strings.Split(parameter, ",") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		if key != "module" {
			fail("unknown option %q (known: module)", key)
		}
		o.modulePrefix = value
	}
	return o
}

func generate(req *pluginpb.CodeGeneratorRequest) (res *pluginpb.CodeGeneratorResponse) {
	features := uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
	res = &pluginpb.CodeGeneratorResponse{SupportedFeatures: proto.Uint64(features)}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*generateError)
			if !ok {
				panic(r)
			}
			res.File = nil
			res.Error = proto.String(e.msg)
		}
	}()
	res.File = generateFiles(req)
	return res
}

type outFile struct{ name, content string }

func generateFiles(req *pluginpb.CodeGeneratorRequest) []*pluginpb.CodeGeneratorResponse_File {
	opts := parseOptions(req.GetParameter())
	registry, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: req.GetProtoFile()})
	if err != nil {
		fail("%v", err)
	}
	packages := map[string][]protoreflect.FileDescriptor{}
	for _, name := range req.GetFileToGenerate() {
		file, err := registry.FindFileByPath(name)
		if err != nil {
			fail("%s: not in the request", name)
		}
		pkg := string(file.Package())
		if pkg == "" {
			fail("%s: a file without a package is not supported", name)
		}
		packages[pkg] = append(packages[pkg], file)
	}
	pkgs := make([]string, 0, len(packages))
	for pkg := range packages {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)

	var out []outFile
	hasService := false
	for _, pkg := range pkgs {
		files := packages[pkg]
		gen := &packageGen{pkg: pkg, files: files, options: opts, imports: map[string]bool{}, names: map[string]string{}}
		out = append(out, outFile{fileBase(pkg) + ".emel", gen.module()})
		for _, file := range files {
			services := file.Services()
			for i := 0; i < services.Len(); i++ {
				hasService = true
				service := services.Get(i)
				base := fileBase(pkg) + "_" + emelagen.Snake(string(service.Name()))
				out = append(out, outFile{base + ".emel", serviceModule(service, opts)})
			}
		}
	}
	out = append(out, outFile{"pb_json.emel", runtime("pb_json.emel")})
	if hasService {
		out = append(out, outFile{"pb_connect.emel", runtime("pb_connect.emel")})
	}

	files := make([]*pluginpb.CodeGeneratorResponse_File, len(out))
	for i, f := range out {
		files[i] = &pluginpb.CodeGeneratorResponse_File{Name: proto.String(f.name), Content: proto.String(f.content)}
	}
	return files
}

func runtime(name string) string {
	b, err := runtimeFS.ReadFile("runtime/" + name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func fileBase(pkg string) string {
	parts := strings.Split(pkg, ".")
	for i, p := range parts {
		parts[i] = emelagen.Snake(p)
	}
	return strings.Join(parts, "_")
}

func qualified(o options, module string) string {
	if o.modulePrefix == "" {
		return module
	}
	return o.modulePrefix + "." + module
}

// sourceName is the name of a .proto file as written in a header.
func sourceName(file protoreflect.FileDescriptor) string {
	return file.Path()
}

func docComment(desc protoreflect.Descriptor, indent string) string {
	loc := desc.ParentFile().SourceLocations().ByDescriptor(desc)
	return emelagen.Doc(loc.LeadingComments, indent)
}

// localTypeName is the name of a message or enum inside its package: `Cancelled.Reason` becomes
// `CancelledReason`.
func localTypeName(desc protoreflect.Descriptor) string {
	full := string(desc.FullName())
	pkg := string(desc.ParentFile().Package())
	if pkg != "" {
		full = full[len(pkg)+1:]
	}
	return strings.ReplaceAll(full, ".", "")
}

func packageOf(desc protoreflect.Descriptor) string {
	return string(desc.ParentFile().Package())
}

const timestamp = "google.protobuf.Timestamp"

type scalarCodec struct {
	typ string
	// dec reads a field, Null as the default value.
	dec string
	// put writes a field, None for the default value.
	put string
	// value writes a value.
	value string
}

func scalar(kind protoreflect.Kind, where string) scalarCodec {
	switch kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return scalarCodec{"Int", "PbJson.int32", "PbJson.put_int32", "PbJson.int32_value"}
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return scalarCodec{"Int64", "PbJson.int64", "PbJson.put_int64", "PbJson.int64_value"}
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return scalarCodec{"Int64", "PbJson.int64", "PbJson.put_uint32", "PbJson.uint32_value"}
	case protoreflect.DoubleKind, protoreflect.FloatKind:
		return scalarCodec{"Float", "PbJson.double", "PbJson.put_double", "PbJson.double_value"}
	case protoreflect.BoolKind:
		return scalarCodec{"Bool", "PbJson.bool", "PbJson.put_bool", "PbJson.bool_value"}
	case protoreflect.StringKind:
		return scalarCodec{"String", "PbJson.string", "PbJson.put_string", "PbJson.string_value"}
	case protoreflect.BytesKind:
		return scalarCodec{"Bytes", "PbJson.bytes", "PbJson.put_bytes", "PbJson.bytes_value"}
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		fail("%s: uint64 and fixed64 are not supported yet", where)
	}
	fail("%s: unexpected kind %v", where, kind)
	return scalarCodec{}
}

// codec is how a value is read and written, always present.
type codec struct{ typ, dec, enc string }

type packageGen struct {
	pkg      string
	files    []protoreflect.FileDescriptor
	options  options
	imports  map[string]bool
	names    map[string]string
	hasEnum  bool
	hasOneof bool
}

func (g *packageGen) module() string {
	var body []string
	for _, file := range g.files {
		for i := 0; i < file.Enums().Len(); i++ {
			body = append(body, g.enumDecl(file.Enums().Get(i)))
		}
		for i := 0; i < file.Messages().Len(); i++ {
			body = append(body, g.messageDecls(file.Messages().Get(i))...)
		}
	}
	dynamicNames := []string{"Decode", "Encode"}
	if g.hasOneof {
		dynamicNames = append(dynamicNames, "Dynamic", "DecodeError")
	}
	if g.hasEnum {
		dynamicNames = append(dynamicNames, "Number", "Text")
	}
	sort.Strings(dynamicNames)
	imports := []string{"import Std.Dynamic.{" + strings.Join(dynamicNames, ", ") + "}"}
	if g.hasEnum {
		imports = append(imports, "import Std.Dynamic.Number")
	}
	imports = append(imports, "import "+qualified(g.options, "PbJson"))
	imports = append(imports, sortedKeys(g.imports)...)

	sources := make([]string, len(g.files))
	for i, f := range g.files {
		sources[i] = sourceName(f)
	}
	return strings.Join([]string{emelagen.Header("protoc-gen-emela", "source: "+strings.Join(sources, ", ")), strings.Join(imports, "\n"), "", strings.Join(body, "\n")}, "\n")
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// claim takes a name of the module. Types and enum variants share one namespace in a module.
func (g *packageGen) claim(name, where string) string {
	if prev, ok := g.names[name]; ok {
		fail("%s: the name %s is also used by %s", where, name, prev)
	}
	g.names[name] = where
	return name
}

// ref is a reference to a message or enum from this package.
func (g *packageGen) ref(desc protoreflect.Descriptor) string {
	name := localTypeName(desc)
	pkg := packageOf(desc)
	if pkg == g.pkg {
		return name
	}
	module := emelagen.Module(fileBase(pkg))
	g.imports["import "+qualified(g.options, module)] = true
	return module + "." + name
}

// enumFn is a function of the module that declares `desc`: `cancelled_reason_number`.
func (g *packageGen) enumFn(desc protoreflect.EnumDescriptor, suffix string) string {
	fn := emelagen.Snake(localTypeName(desc)) + "_" + suffix
	pkg := packageOf(desc)
	if pkg == g.pkg {
		return fn
	}
	g.ref(desc)
	return emelagen.Module(fileBase(pkg)) + "." + fn
}

// ---- enum ----

func (g *packageGen) enumDecl(e protoreflect.EnumDescriptor) string {
	g.hasEnum = true
	typeName := string(e.FullName())
	name := g.claim(localTypeName(e), typeName)
	unrecognized := g.claim(name+"Unrecognized", typeName)

	type variant struct {
		variant, name string
		number        int32
	}
	type byNumber struct {
		number  int32
		variant string
	}
	var variants []variant
	var numbers []byNumber
	seen := map[int32]bool{}
	for i := 0; i < e.Values().Len(); i++ {
		v := e.Values().Get(i)
		vname := string(v.Name())
		vv := g.claim(emelagen.Pascal(vname), typeName+"."+vname)
		if !seen[int32(v.Number())] {
			seen[int32(v.Number())] = true
			numbers = append(numbers, byNumber{int32(v.Number()), vv})
		}
		variants = append(variants, variant{vv, vname, int32(v.Number())})
	}

	fn := emelagen.Snake(name)
	var l lines
	l.add(docComment(e, "") + "pub enum " + name + " {")
	for _, v := range variants {
		l.add("  " + v.variant)
	}
	l.add("  "+unrecognized+"(Int)", "} derive Eq, Show", "")

	l.add("## The number of a value of "+name+".", "pub fn "+fn+"_number(e: "+name+") -> Int {", "  e match {")
	for _, v := range variants {
		l.add(fmt.Sprintf("    %s -> %d", v.variant, v.number))
	}
	l.add("    "+unrecognized+"(n) -> n", "  }", "}", "")

	l.add("## The value of "+name+" with the number `n`. An unknown number is kept.",
		"pub fn "+fn+"_from_number(n: Int) -> "+name+" {", "  n match {")
	for _, n := range numbers {
		l.add(fmt.Sprintf("    %d -> %s", n.number, n.variant))
	}
	l.add("    _ -> "+unrecognized+"(n)", "  }", "}", "")

	l.add("## The value of "+name+" with the name `s` in the .proto file.",
		"pub fn "+fn+"_from_name(s: String) -> Option["+name+"] {", "  s match {")
	for _, v := range variants {
		l.add("    " + emelagen.String(v.name) + " -> Some(" + v.variant + ")")
	}
	l.add("    _ -> None", "  }", "}", "")

	l.add("impl "+name+": Encode {", "  fn to_dynamic(self) {", "    self match {")
	for _, v := range variants {
		l.add("      " + v.variant + " -> Text(" + emelagen.String(v.name) + ")")
	}
	l.add("      "+unrecognized+"(n) -> Number(Number.from_int(n))", "    }", "  }", "}", "")

	l.add("impl "+name+": Decode {", "  fn from_dynamic(d) {",
		"    PbJson.enum_value(d, "+fn+"_from_name, "+fn+"_from_number)", "  }", "}", "")
	return l.String()
}

type lines []string

func (l *lines) add(s ...string) { *l = append(*l, s...) }

func (l lines) String() string { return strings.Join(l, "\n") }

// ---- message ----

func (g *packageGen) messageDecls(m protoreflect.MessageDescriptor) []string {
	var out []string
	for i := 0; i < m.Enums().Len(); i++ {
		out = append(out, g.enumDecl(m.Enums().Get(i)))
	}
	for i := 0; i < m.Messages().Len(); i++ {
		nested := m.Messages().Get(i)
		if nested.IsMapEntry() {
			continue
		}
		out = append(out, g.messageDecls(nested)...)
	}
	return append(out, g.messageDecl(m))
}

// member is a field of the generated type: a field of the message, or a oneof.
type member struct {
	field, typ string
	// encode is the `("jsonName", Option[Dynamic])` pairs for `PbJson.object`.
	encode []string
	decode string
	decl   string
	helper string
}

func (g *packageGen) messageDecl(m protoreflect.MessageDescriptor) string {
	name := g.claim(localTypeName(m), string(m.FullName()))
	var members []member
	oneofsDone := map[protoreflect.FullName]bool{}
	for i := 0; i < m.Fields().Len(); i++ {
		f := m.Fields().Get(i)
		if o := f.ContainingOneof(); o != nil && !o.IsSynthetic() {
			if !oneofsDone[o.FullName()] {
				oneofsDone[o.FullName()] = true
				members = append(members, g.oneofMember(name, o))
			}
			continue
		}
		members = append(members, g.fieldMember(f))
	}

	var l lines
	for _, mem := range members {
		if mem.decl != "" {
			l.add(mem.decl)
		}
	}

	if len(members) == 0 {
		l.add(docComment(m, "")+"pub type "+name+"() derive Eq, Show", "")
	} else {
		l.add(docComment(m, "") + "pub type " + name + "(")
		for _, mem := range members {
			l.add("  " + mem.field + ": " + mem.typ + ",")
		}
		l.add(") derive Eq, Show", "")
	}

	l.add("impl "+name+": Encode {", "  fn to_dynamic(self) {")
	var pairs []string
	for _, mem := range members {
		pairs = append(pairs, mem.encode...)
	}
	if len(pairs) == 0 {
		l.add("    PbJson.object([])")
	} else {
		l.add("    PbJson.object([")
		for _, p := range pairs {
			l.add("      " + p + ",")
		}
		l.add("    ])")
	}
	l.add("  }", "}", "")

	l.add("impl "+name+": Decode {", "  fn from_dynamic(d) {")
	if len(members) == 0 {
		l.add("    PbJson.expect_object(d)", "    "+name+"()")
	} else {
		l.add("    " + name + "(")
		for _, mem := range members {
			l.add("      " + mem.field + ": " + mem.decode + ",")
		}
		l.add("    )")
	}
	l.add("  }", "}", "")

	for _, mem := range members {
		if mem.helper != "" {
			l.add(mem.helper)
		}
	}
	return l.String()
}

// valueCodec is how a value of a singular message, enum or scalar is read and written.
func (g *packageGen) valueCodec(f protoreflect.FieldDescriptor, where string) codec {
	switch f.Kind() {
	case protoreflect.EnumKind:
		return codec{g.ref(f.Enum()), "Decode.from_dynamic", "Encode.to_dynamic"}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return g.messageCodec(f.Message(), where)
	default:
		s := scalar(f.Kind(), where)
		return codec{s.typ, s.dec, s.value}
	}
}

func (g *packageGen) messageCodec(m protoreflect.MessageDescriptor, where string) codec {
	typeName := string(m.FullName())
	if typeName == timestamp {
		g.imports["import Std.Instant.{Instant}"] = true
		return codec{"Instant", "PbJson.timestamp", "PbJson.timestamp_value"}
	}
	if strings.HasPrefix(typeName, "google.protobuf.") {
		fail("%s: %s is not supported yet", where, typeName)
	}
	return codec{g.ref(m), "Decode.from_dynamic", "Encode.to_dynamic"}
}

func (g *packageGen) noteType(typ string) {
	if strings.Contains(typ, "Bytes") {
		g.imports["import Std.Bytes.{Bytes}"] = true
	}
	if strings.Contains(typ, "Map[") {
		g.imports["import Std.Map.{Map}"] = true
	}
}

// explicitPresence is whether a scalar or enum field tells a default value from an unset one.
func explicitPresence(f protoreflect.FieldDescriptor) bool {
	return f.HasPresence() && f.Cardinality() != protoreflect.Required
}

func (g *packageGen) fieldMember(f protoreflect.FieldDescriptor) member {
	where := string(f.ContainingMessage().FullName()) + "." + string(f.Name())
	field := emelagen.Ident(string(f.Name()))
	key := emelagen.String(f.JSONName()) + ", " + emelagen.String(string(f.Name()))
	self := "self." + field
	var typ, decoder, put string

	switch {
	case f.IsMap():
		if f.MapKey().Kind() != protoreflect.StringKind {
			fail("%s: only maps with string keys are supported yet", where)
		}
		c := g.valueCodec(f.MapValue(), where)
		typ = "Map[String, " + c.typ + "]"
		decoder = "PbJson.string_map(" + c.dec + ")"
		put = "PbJson.put_string_map(" + self + ", " + c.enc + ")"
	case f.IsList():
		c := g.valueCodec(f, where)
		typ = "List[" + c.typ + "]"
		decoder = "PbJson.repeated(" + c.dec + ")"
		put = "PbJson.put_repeated(" + self + ", " + c.enc + ")"
	case f.Kind() == protoreflect.MessageKind || f.Kind() == protoreflect.GroupKind:
		c := g.messageCodec(f.Message(), where)
		typ = "Option[" + c.typ + "]"
		decoder = "PbJson.message(" + c.dec + ")"
		put = "PbJson.put_message(" + self + ", " + c.enc + ")"
	case f.Kind() == protoreflect.EnumKind:
		e := g.ref(f.Enum())
		if explicitPresence(f) {
			typ = "Option[" + e + "]"
			decoder = "PbJson.present(Decode.from_dynamic)"
			put = "PbJson.put_present(" + self + ", Encode.to_dynamic)"
		} else {
			typ = e
			decoder = "Decode.from_dynamic"
			put = "PbJson.put_enum(" + g.enumFn(f.Enum(), "number") + "(" + self + "), Encode.to_dynamic(" + self + "))"
		}
	default:
		s := scalar(f.Kind(), where)
		if explicitPresence(f) {
			typ = "Option[" + s.typ + "]"
			decoder = "PbJson.present(" + s.dec + ")"
			put = "PbJson.put_present(" + self + ", " + s.value + ")"
		} else {
			typ = s.typ
			decoder = s.dec
			put = s.put + "(" + self + ")"
		}
	}
	g.noteType(typ)
	return member{
		field:  field,
		typ:    typ,
		encode: []string{"(" + emelagen.String(f.JSONName()) + ", " + put + ")"},
		decode: "PbJson.field(d, " + key + ", " + decoder + ")",
	}
}

func (g *packageGen) oneofMember(messageName string, o protoreflect.OneofDescriptor) member {
	g.hasOneof = true
	parent := string(o.Parent().FullName())
	oname := string(o.Name())
	enumName := g.claim(messageName+emelagen.Pascal(oname), parent+"."+oname)
	field := emelagen.Ident(oname)

	type oneofCase struct {
		codec
		variant, json, proto string
	}
	var cases []oneofCase
	for i := 0; i < o.Fields().Len(); i++ {
		f := o.Fields().Get(i)
		fname := string(f.Name())
		c := g.valueCodec(f, parent+"."+fname)
		g.noteType(c.typ)
		cases = append(cases, oneofCase{
			codec:   c,
			variant: g.claim(emelagen.Pascal(oname)+emelagen.Pascal(fname), parent+"."+fname),
			json:    f.JSONName(),
			proto:   fname,
		})
	}

	var decl lines
	decl.add("## The fields of the oneof `"+oname+"` of "+messageName+", of which at most one is set.",
		"pub enum "+enumName+" {")
	for _, c := range cases {
		decl.add("  " + c.variant + "(" + c.typ + ")")
	}
	decl.add("} derive Eq, Show", "")

	var encode []string
	for _, c := range cases {
		encode = append(encode, strings.Join([]string{
			"(" + emelagen.String(c.json) + ", self." + field + " match {",
			"        Some(" + c.variant + "(v)) -> Some(" + c.enc + "(v))",
			"        _ -> None",
			"      })",
		}, "\n"))
	}

	fn := "decode_" + emelagen.Snake(messageName) + "_" + emelagen.Snake(oname)
	var helper lines
	helper.add("fn " + fn + "(d: Dynamic) -> Option[" + enumName + "] fails DecodeError {")
	for i, c := range cases {
		key := emelagen.String(c.json) + ", " + emelagen.String(c.proto)
		head := "  } else if"
		if i == 0 {
			head = "  if"
		}
		helper.add(head + " PbJson.has(d, " + key + ") {\n    Some(" + c.variant + "(PbJson.field(d, " + key + ", " + c.dec + ")))")
	}
	helper.add("  } else {", "    None", "  }", "}", "")

	return member{
		field:  field,
		typ:    "Option[" + enumName + "]",
		encode: encode,
		decode: fn + "(d)",
		decl:   decl.String(),
		helper: helper.String(),
	}
}

// ---- services ----

func methodKind(m protoreflect.MethodDescriptor) string {
	switch {
	case m.IsStreamingClient() && m.IsStreamingServer():
		return "bidi_streaming"
	case m.IsStreamingClient():
		return "client_streaming"
	case m.IsStreamingServer():
		return "server_streaming"
	}
	return "unary"
}

func serviceModule(service protoreflect.ServiceDescriptor, o options) string {
	serviceName := string(service.FullName())
	imports := map[string]bool{
		"import Std.Http.Request.{Request, Post}":                 true,
		"import Std.Http.Response.{Response}":                     true,
		"import " + qualified(o, "PbConnect"):                     true,
		"import " + qualified(o, "PbConnect") + ".{ConnectError}": true,
	}
	typeRef := func(m protoreflect.MessageDescriptor) string {
		if strings.HasPrefix(string(m.FullName()), "google.protobuf.") {
			fail("%s: %s as a request or response is not supported yet", serviceName, m.FullName())
		}
		module := emelagen.Module(fileBase(packageOf(m)))
		imports["import "+qualified(o, module)] = true
		return module + "." + localTypeName(m)
	}

	name := string(service.Name())
	var skipped []string
	type op struct{ op, input, output, procedure, doc string }
	var ops []op
	for i := 0; i < service.Methods().Len(); i++ {
		method := service.Methods().Get(i)
		if kind := methodKind(method); kind != "unary" {
			skipped = append(skipped, "# "+string(method.Name())+": "+kind+" methods are not generated yet.")
			continue
		}
		ops = append(ops, op{
			op:        emelagen.Ident(emelagen.Snake(string(method.Name()))),
			input:     typeRef(method.Input()),
			output:    typeRef(method.Output()),
			procedure: serviceName + "/" + string(method.Name()),
			doc:       docComment(method, "  "),
		})
	}

	source := sourceName(service.ParentFile())
	if len(ops) == 0 {
		parts := append([]string{emelagen.Header("protoc-gen-emela", "source: "+source), "# " + serviceName + " has no unary methods."}, skipped...)
		return strings.Join(append(parts, ""), "\n")
	}

	var l lines
	l.add(emelagen.Header("protoc-gen-emela", "source: "+source), strings.Join(sortedKeys(imports), "\n"), "")
	if len(skipped) > 0 {
		l.add(skipped...)
		l.add("")
	}

	l.add(docComment(service, "")+"## "+serviceName+". Write the server as a handler of this effect, and call the server"+
		"\n## with "+name+"Client.", "pub effect "+name+" {")
	for _, o := range ops {
		l.add(o.doc + "  suspend fn " + o.op + "(request: " + o.input + ") -> " + o.output + " fails ConnectError")
	}
	l.add("}", "")

	l.add("## Calls the server at `base_url` over Connect (JSON). Needs Http. A request that is not sent or",
		"## a response that is not read fails with ConnectError too (`unavailable`, `internal`).",
		"pub handler "+name+"Client(base_url: String): "+name+" {",
		"  init(base_url: String) {",
		"    Self(base_url:)",
		"  }")
	for _, o := range ops {
		l.add("", "  suspend fn "+o.op+"(request, resume) {",
			"    resume(PbConnect.call(self.base_url, "+emelagen.String(o.procedure)+", request))", "  }")
	}
	l.add("}", "")

	l.add("## Answers `request` if it is a procedure of "+serviceName+", with the handler of "+name+".",
		"## A request that is not JSON is answered with `invalid_argument`, and a ConnectError of the handler",
		"## with its code. None when `request` is not a procedure of this service.",
		"pub fn serve(request: Request) -> Option[Response] uses { "+name+" } {",
		"  service <- "+name,
		"  (request.method, request.segments()) match {")
	for _, o := range ops {
		svc, method, _ := strings.Cut(o.procedure, "/")
		l.add("    (Post, [" + emelagen.String(svc) + ", " + emelagen.String(method) + "]) -> Some(PbConnect.serve_unary(request.body, service." + o.op + "))")
	}
	l.add("    _ -> None", "  }", "}", "")
	return l.String()
}
