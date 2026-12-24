set shell := ["bash", "-euo", "pipefail", "-c"]

export greeting := "hello"
target := "world"

lines name="x":
    echo "{{ greeting }} {{ target }}" > "{{ name }}"
    @echo "$greeting"
    # shellcheck disable=SC2016
    echo '$HOME stays literal'

exported $word:
    echo "${word}"

[positional-arguments]
[script("bash")]
positional +names:
    set -euo pipefail
    for name in "$@"; do echo "${name}"; done

shebang:
    #!/bin/sh
    set -eu
    dir=$(mktemp -d)
    echo "$dir"

[script]
default-interpreter:
    printf '%s\n' "{{ target }}"

python:
    #!/usr/bin/env python3
    print(f"{1 + 1}")
