# Lua

Lua output rejects invalid boolean and numeric scalars by default. For trusted input,
`--security-allow-unsafe-lua-scalars` restores the previous raw scalar output, which
can execute code when the output is loaded. Custom `--lua-prefix` and `--lua-suffix`
values are also Lua code and must be trusted.

An encoding error may leave partial output. Discard output when yq fails.