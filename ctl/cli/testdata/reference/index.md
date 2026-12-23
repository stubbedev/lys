---
title: Reference
outline: 2
---

<div v-pre>

# Reference

Every command of `lysctl`, from the declarations its help is made of.

```sh
lysctl NOUN VERB [ARGUMENT]... [OPTION]...
```

## Apps

| Name | Meaning |
| --- | --- |
| [`fruit`](/ctl/reference/fruit) | A noun with every kind of operation |

## More

| Name | Meaning |
| --- | --- |
| `completion` | Print the completions of a shell |

## Options

| Name | Meaning |
| --- | --- |
| `-h, --help` | Show how to use the command |
| `    --json` | Print the result as JSON, a watch as one line for each value |
| `    --version` | Print the version |

## Exit status

| Name | Meaning |
| --- | --- |
| `0` | done |
| `1` | failed |
| `2` | the command line is wrong |
| `3` | the service is not running |
| `4` | refused or cancelled |
| `5` | the service speaks another version of its protocol |

</div>
