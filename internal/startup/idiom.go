package startup

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// evalIdiom evaluates the body of $(...) or `...`. Only a fixed set of
// side-effect-free forms found in widely used eggs is recognised:
//
//	[[ [!] -f|-e|-d|-s PATH ]] && printf %s TEXT [|| printf %s TEXT]
//	[ [!] -f|-e|-d|-s PATH ] && printf %s TEXT [|| printf %s TEXT]
//	cat PATH
//
// Nothing is ever executed: tests are stat(2) calls and cat is a bounded read
// of a file below the working directory.
func (p *parser) evalIdiom(body string, offset int) ([]piece, error) {
	if p.depth >= maxIdiomDepth {
		return nil, p.syntaxErr(offset, "command substitutions nested too deeply")
	}
	sub := &parser{src: body, opts: p.opts, idiom: true, depth: p.depth + 1, skipReads: p.skipReads}
	pieces, err := sub.matchIdiom()
	if err != nil {
		var se *SyntaxError
		if errors.As(err, &se) {
			start := offset + 1
			if p.src[offset] == '$' {
				start++
			}
			return nil, &SyntaxError{Offset: start + se.Offset, Msg: se.Msg}
		}
		return nil, err
	}
	return trimTrailingNewlines(pieces), nil
}

func (p *parser) unsupportedIdiom(why string) error {
	return p.syntaxErr(p.pos, "unsupported command substitution (%s); only `[[ -f FILE ]] && printf %%s \"...\" [|| printf %%s \"...\"]` and `cat FILE` are supported without a shell", why)
}

func (p *parser) matchIdiom() ([]piece, error) {
	if err := p.run(); err != nil {
		return nil, err
	}
	toks := p.tokens
	isWord := func(i int, raw string) bool {
		return i < len(toks) && toks[i].raw == raw
	}
	if len(toks) == 0 {
		return nil, p.unsupportedIdiom("empty")
	}

	if isWord(0, "cat") {
		if len(toks) != 2 || p.pos != len(p.src) {
			return nil, p.unsupportedIdiom("cat takes exactly one file")
		}
		content, err := p.readFile(toks[1].value())
		if err != nil {
			return nil, err
		}
		return []piece{{content, false}}, nil
	}

	var closer string
	switch {
	case isWord(0, "[["):
		closer = "]]"
	case isWord(0, "["):
		closer = "]"
	default:
		return nil, p.unsupportedIdiom(fmt.Sprintf("command %q", toks[0].raw))
	}
	i := 1
	negate := isWord(i, "!")
	if negate {
		i++
	}
	if i+2 >= len(toks) {
		return nil, p.unsupportedIdiom("malformed test")
	}
	testOp := toks[i].raw
	path := toks[i+1].value()
	i += 2
	if !isWord(i, closer) || i+1 != len(toks) {
		return nil, p.unsupportedIdiom("test must be a single file test closed by " + closer)
	}
	result, err := p.fileTest(testOp, path)
	if err != nil {
		return nil, p.unsupportedIdiom(err.Error())
	}
	result = result != negate

	if !strings.HasPrefix(p.src[p.pos:], "&&") {
		return nil, p.unsupportedIdiom("test must be followed by && printf %s")
	}
	thenText, err := p.printfBranch(result)
	if err != nil {
		return nil, err
	}
	var elseText []piece
	if p.pos < len(p.src) {
		if !strings.HasPrefix(p.src[p.pos:], "||") {
			return nil, p.unsupportedIdiom("expected || printf %s TEXT")
		}
		elseText, err = p.printfBranch(!result)
		if err != nil {
			return nil, err
		}
		if p.pos != len(p.src) {
			return nil, p.unsupportedIdiom("unexpected operator after printf")
		}
	}
	if result {
		return thenText, nil
	}
	return elseText, nil
}

func (p *parser) printfBranch(selected bool) ([]piece, error) {
	branch := parser{src: p.src, pos: p.pos + 2, opts: p.opts, idiom: true, depth: p.depth, skipReads: p.skipReads || !selected}
	if err := branch.run(); err != nil {
		return nil, err
	}
	toks := branch.tokens
	if len(toks) != 3 || toks[0].raw != "printf" || toks[1].value() != "%s" {
		return nil, p.unsupportedIdiom("expected printf %s TEXT")
	}
	p.pos = branch.pos
	return toks[2].pieces, nil
}

func (p *parser) fileTest(op, path string) (bool, error) {
	if path == "" {
		return false, errors.New("empty path in file test")
	}
	fi, err := os.Stat(p.resolve(path))
	switch op {
	case "-e":
		return err == nil, nil
	case "-f":
		return err == nil && fi.Mode().IsRegular(), nil
	case "-d":
		return err == nil && fi.IsDir(), nil
	case "-s":
		return err == nil && fi.Mode().IsRegular() && fi.Size() > 0, nil
	}
	return false, fmt.Errorf("file test %q (supported: -e -f -d -s)", op)
}

func (p *parser) resolve(path string) string {
	if filepath.IsAbs(path) || p.opts.Dir == "" {
		return path
	}
	return filepath.Join(p.opts.Dir, path)
}

// readFile implements `cat PATH`: a regular file below the working directory,
// at most MaxFileBytes long. The open is confined to the working directory
// (symlinks cannot leave it) and never blocks, so a FIFO is rejected by the
// regular-file check instead of stalling startup.
func (p *parser) readFile(path string) (string, error) {
	clean := filepath.Clean(path)
	if path == "" || !filepath.IsLocal(clean) {
		return "", &ExpansionError{fmt.Sprintf("cat %q: only relative paths inside the working directory are allowed", path)}
	}
	if p.skipReads {
		return "", nil
	}
	root, err := os.OpenRoot(cmp.Or(p.opts.Dir, "."))
	if err != nil {
		return "", &ExpansionError{fmt.Sprintf("cat %q: %v", path, err)}
	}
	defer root.Close()
	f, err := root.OpenFile(clean, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", &ExpansionError{fmt.Sprintf("cat %q: %v", path, err)}
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return "", &ExpansionError{fmt.Sprintf("cat %q: not a regular file", path)}
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return "", &ExpansionError{fmt.Sprintf("cat %q: %v", path, err)}
	}
	if len(data) > MaxFileBytes {
		return "", &ExpansionError{fmt.Sprintf("cat %q: file larger than %d bytes", path, MaxFileBytes)}
	}
	if strings.IndexByte(string(data), 0) >= 0 {
		return "", &ExpansionError{fmt.Sprintf("cat %q: file contains NUL bytes", path)}
	}
	return string(data), nil
}

func trimTrailingNewlines(pieces []piece) []piece {
	for len(pieces) > 0 {
		last := &pieces[len(pieces)-1]
		last.text = strings.TrimRight(last.text, "\n")
		if last.text != "" {
			break
		}
		pieces = pieces[:len(pieces)-1]
	}
	return pieces
}
