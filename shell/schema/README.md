# lys-shell config JSON Schema

`lys-shell-config.schema.json` is generated from the config types in `desktop/config/`.
After a change to them, regenerate it:

```sh
just shell::config-reference
```

An editor with a YAML language server completes and checks `config.yaml` with it. lys-shell
writes the schema of its version beside the config, and the file it creates starts with:

```yaml
# yaml-language-server: $schema=./schema.json
```

The published copy:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/stubbedev/lys/main/shell/schema/lys-shell-config.schema.json
```
