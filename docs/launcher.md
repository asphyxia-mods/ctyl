# `ctyl-launch`: startup semantics

`ctyl-launch` (`/usr/bin/ctyl-launch`) is the container entrypoint. It is a statically linked Go binary built using only the Go standard library. It parses the panel's startup template into an argument list and replaces itself with the server process via `execve(2)`.

Because the image has no shell and the launcher doesn't fork or wrap the server, the JVM runs directly as PID 1. Signals, stdin, the TTY, and exit codes go straight to and from the server, just like yolks' `exec env ${PARSED}`.

The exact behavior is covered by unit and fuzz tests in `internal/startup/startup_test.go` and end-to-end binary tests in `internal/launch/*_test.go`.

## How panels pass startup commands

Both Pterodactyl and Calagopus pass the egg's startup template unexpanded in `STARTUP` (`'invocation' => $server->startup` in Pterodactyl's `ServerConfigurationStructureService`, `invocation: self.startup` in Calagopus), with variable values provided as regular environment variables. That lets `ctyl-launch` tokenize the template first and substitute values afterward, so a variable value can't inject quotes, shell operators, command substitutions, or globs.

## Invocation modes

| Command | Behavior |
|---|---|
| `ctyl-launch` with `STARTUP` set | Parses `STARTUP` and execs the resulting command. |
| `ctyl-launch CMD ARGS...` (e.g. `docker run IMAGE java -version`) | Execs `CMD ARGS...` directly and ignores `STARTUP`. |
| `ctyl-launch --print-plan [CMD...]` | Prints the resolved binary path, argv, and environment as JSON and exits. Helpful for checking an egg before deploying it. |
| `ctyl-launch --version` | Prints the launcher version. |

## Template syntax

The launcher accepts a small subset of POSIX shell word syntax. Anything outside that subset returns an error with the byte offset and reason instead of trying to guess.

### Words, quoting, and escapes

| Syntax | Meaning |
|---|---|
| space, tab, newline, CR | Separates arguments |
| `'text'` | Literal text with no expansion. Putting `{{X}}` inside single quotes raises an error since it's almost always a mistake. |
| `"text"` | Single argument; expands `{{X}}`, `${X}`, `$X`, and supported idioms without splitting on whitespace. `\"`, `\\`, `\$`, `` \` ``, and backslash-newline act as escapes; other backslashes stay literal. |
| `\c` (unquoted) | Literal character `c`; backslash-newline continues the line |
| `""` or `''` | Empty string argument |

### Variables

`{{NAME}}`, `${NAME}`, and `$NAME` all work the same way. `NAME` must match `[A-Za-z_][A-Za-z0-9_]*`.

* **Unset variables fail with exit code 2** so typos don't silently turn into empty arguments. Set `CTYL_ALLOW_UNSET=1` if you want unset variables to expand to an empty string instead.
* **Inside double quotes**, a variable always stays within a single argument.
* **Outside quotes**, a variable's value is split on spaces, tabs, and newlines into separate arguments (like standard shell word splitting). This keeps patterns like `java {{JVM_FLAGS}} -jar {{SERVER_JARFILE}}` working. Splitting only separates arguments: quotes, `;`, `|`, `$(...)`, and `*` inside the value remain plain text. An empty unquoted variable produces no argument.
* If a value might contain spaces and should stay one argument, wrap it in double quotes (e.g. `-jar "{{SERVER_JARFILE}}"`).
* **Strict mode (`CTYL_STRICT_VARIABLES=1`):** Disables splitting for unquoted variables unless they're listed in `CTYL_ARGLIST_VARIABLES` (comma-separated, e.g. `JVM_FLAGS,EXTRA_ARGS`).

Other shell expansions like `${X:-default}`, `${#X}`, `$1`, `$@`, `$?`, `{{a b}}`, and `{{server.x}}` are rejected.

### Arithmetic

Eggs often calculate JVM heap sizes from `SERVER_MEMORY`, so `$((EXPR))` is built into the launcher:

```
java -Xms$(({{SERVER_MEMORY}}*80/100))M -Xmx$(({{SERVER_MEMORY}}*80/100))M -jar {{SERVER_JARFILE}}
```

`EXPR` allows:

* decimal integers,
* variables written as `{{NAME}}`, `${NAME}`, `$NAME`, or bare `NAME`,
* binary `+ - * / %` and unary `+ -` with standard operator precedence,
* parentheses and whitespace.

Compared to bash, the evaluator is stricter to avoid surprises and injection bugs:

* **Variable values must be plain decimal integers** (`-?[0-9]+`, no leading zeros) and are never parsed as expressions. In bash, `X='a[$(id)]'` runs `id` and `X='2+3'` evaluates as math; here both fail.
* Unset variables fail, even with `CTYL_ALLOW_UNSET=1` (an empty string isn't an integer).
* Leading zeros (`010`), hex (`0x`), and `base#n` literals are rejected so they can't be misread as octal or other bases.
* Assignments (`=`, `+=`, etc.), `++`, `--`, `**`, comparisons, bitwise/logical operators, `?:`, `,`, array subscripts, quotes, `$(...)`, and nested `$((...))` aren't supported.
* Math uses 64-bit signed integers with division/remainder truncating toward zero (like bash). Overflow and division by zero return an error.
* Nesting of parentheses and unary operators is capped at 32 levels.

The result is inserted as a decimal integer without word splitting or globbing, so it works anywhere inside a word, inside double quotes, or in an environment variable assignment.

Note that on Pterodactyl and Calagopus, `SERVER_MEMORY=0` means unlimited memory. In the example above, that produces `-Xmx0M` and Java won't start (same as in bash). Using `-XX:MaxRAMPercentage=80` avoids this because the JVM reads the container memory limit directly and handles unlimited memory gracefully.

### Leading environment assignments

Leading `NAME=value` words set environment variables for the server process, like `env(1)` (for example, `MALLOC_ARENA_MAX=2 java -jar server.jar`). Values in assignments aren't split. Any `NAME=value` appearing after the command name is treated as a normal argument.

### Globs

Unquoted `*`, `?`, and `[...]` in the template match files relative to the working directory, skipping leading dots and sorting matches like bash, with one extra safeguard:

* **One match:** replaced with that path.
* **No match:** kept as-is with a warning (standard bash behavior, which `java -cp libs/*` expects).
* **Multiple matches:** returns an error. Otherwise `java -jar forge-*.jar` with both a server jar and an installer jar in the folder would silently launch the installer because it sorts first.

Expansion stops with an error if any path component produces more than 64 matches. A malformed pattern such as an unclosed `[` stays literal. Variable values and `cat` output are never treated as glob patterns.

### Compatibility idioms

Several Forge, NeoForge, and Technic eggs include small inline shell checks. `ctyl-launch` recognizes these exact read-only forms and evaluates them directly without running a shell:

```
$( [[ [!] -f|-e|-d|-s PATH ]] && printf %s "TEXT" [ || printf %s "TEXT" ] )
$( [ [!] -f|-e|-d|-s PATH ] && printf %s "TEXT" [ || printf %s "TEXT" ] )
$(cat PATH)        `cat PATH`
```

* File checks call `stat(2)` relative to the working directory.
* `TEXT` is expanded like a double-quoted string, then split on whitespace and globbed just like an unquoted shell command substitution (so `printf %s "-jar {{SERVER_JARFILE}}"` becomes two arguments).
* `cat PATH` reads a regular file inside the working directory (no absolute paths, `..`, or symlinks escaping the working directory), up to 64 KiB, with no NUL bytes. FIFOs, devices, and other special files are rejected without blocking. Trailing newlines are stripped, and unquoted output is split on whitespace without globbing or re-parsing.
* Nesting is limited to 2 levels. Both branches must use supported syntax and reference defined variables. Only the selected branch reads files with `cat`. For example, Forge Enhanced can start with `unix_args.txt` even when the legacy `.serverjar` file is absent.
* Any other `$(...)` or backtick expression is rejected.

This covers the official Forge egg (`$( [[ ! -f unix_args.txt ]] && printf %s "-jar {{SERVER_JARFILE}}" || printf %s "@unix_args.txt" )`), the `user_jvm_args.txt` variant, and `` -jar `cat .serverjar` ``.

### Rejected syntax

| Input | Reason |
|---|---|
| `;` `&&` `\|\|` `\|` `&` | Command lists, pipelines, and background jobs require a shell |
| `>` `>>` `<` `2>&1` | Redirections require a shell |
| `(` `)` | Subshells |
| `{a,b}` or stray `{` / `}` | Brace expansion |
| `~/x` at the start of a word | Tilde expansion (use `{{HOME}}` instead) |
| `#` at the start of a word | Shell comments |
| Control characters other than tab/CR/LF, NUL, invalid UTF-8 | Invalid input |
| Unterminated quotes, `$(`, or `{{` | Syntax error |

Templates are limited to 64 KiB, 4096 arguments, and 128 KiB per argument (Linux's `MAX_ARG_STRLEN`).

## Command lookup

If the command contains `/`, it is executed as given relative to the working directory. Otherwise it is looked up in `PATH` while skipping relative `PATH` entries so a file placed in `/home/container/java` can't shadow `/usr/bin/java`. The image sets `PATH=/usr/bin:/bin`, so only binaries in the image or explicitly referenced in the server directory can run.

## Environment variables

The server inherits the container environment, any leading assignments from `STARTUP`, plus:

* `TZ=UTC` if `TZ` isn't set or is empty (matching standard yolks),
* `INTERNAL_IP` set to the container's outbound source IP if not already set (computed via a UDP socket connect without sending any packets, replacing yolks' `ip route` call).

The image sets `HOME=/home/container`, `LANG=C.UTF-8`, `JAVA_HOME=/usr/lib/jvm/default-jvm`, and `PATH`. The launcher doesn't add or modify any JVM flags.

## Root and UID checks

`ctyl-launch` refuses to run as UID 0 in the host's initial user namespace (exit code 3). Running as UID 0 inside a user namespace (rootless Docker, `userns-remap`, or Wings rootless mode) is allowed. Set `CTYL_ALLOW_ROOT=1` to bypass this check if needed.

If the current UID isn't in `/etc/passwd`, the launcher prints a heads-up. On Java 17 and older, that causes `user.name` and `user.home` to show up as `?` (Java 19+ uses `$HOME`). The image defaults to `container` (`988:988`), matching Wings' default user.

## Startup output

Unless `CTYL_QUIET=1` is set, the launcher logs three lines before execing Java:

```
[ctyl] image java_21 (wolfi)
[ctyl] java 21.0.13.1+-wolfi-r0 (wolfi openjdk-21-21.0.13.1-r0, Linux/x86_64)
[ctyl] exec java -Xms128M -XX:MaxRAMPercentage=95.0 -jar server.jar
```

Arguments on the `exec` line are shell-quoted so you can see exact argument boundaries. Warnings and errors go to stderr prefixed with `ctyl-launch:`.

## Exit codes

| Code | Meaning |
|---|---|
| Server's exit code | Command executed normally |
| 2 | Startup template failed to parse or expand |
| 3 | Refused to run as real root |
| 126 | Command found but not executable |
| 127 | Command not found |

## Environment options

| Variable | Effect |
|---|---|
| `STARTUP` | Startup template provided by the panel |
| `CTYL_STRICT_VARIABLES=1` | Disables word splitting on unquoted variables |
| `CTYL_ARGLIST_VARIABLES=A,B` | Comma-separated list of variables still allowed to split under strict mode |
| `CTYL_ALLOW_UNSET=1` | Expands unset variables to `""` instead of failing |
| `CTYL_ALLOW_ROOT=1` | Allows running as real root (UID 0 in the initial user namespace) |
| `CTYL_QUIET=1` | Hides the `[ctyl]` startup banner |
