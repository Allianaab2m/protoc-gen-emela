// Names in generated Emela code.

// Reserved words of Emela (spec 3.1). None of them can be an identifier.
const reserved = new Set([
  "fn", "type", "enum", "error", "const", "trait", "impl", "effect", "handler", "layer", "import",
  "pub", "opaque", "suspend",
  "if", "else", "match", "where", "fail", "escape", "use", "with", "assert", "loop",
  "self", "Self", "as",
]);

/** A field or function name, with `_` appended when it is a reserved word. */
export function safeIdent(name: string): string {
  return reserved.has(name) ? `${name}_` : name;
}

/** `snake_case` or `SCREAMING_CASE` or `camelCase` to `PascalCase`. */
export function pascal(name: string): string {
  return snakeWords(name)
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1).toLowerCase())
    .join("");
}

/** `PascalCase` or `camelCase` or `SCREAMING_CASE` to `snake_case`. */
export function snake(name: string): string {
  return snakeWords(name).map((w) => w.toLowerCase()).join("_");
}

function snakeWords(name: string): string[] {
  return name
    .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
    .replace(/([A-Z]+)([A-Z][a-z])/g, "$1_$2")
    .split(/_+/)
    .filter((w) => w.length > 0);
}

/**
 * The module name of a file name (spec 4.1): `menu_v1` becomes `MenuV1`. A digit right after
 * `_` is kept as is.
 */
export function moduleName(fileBase: string): string {
  return fileBase
    .split("_")
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join("");
}
