import { describe, expect, it } from 'vitest';
import { highlight, language, type Token } from './highlight';

const kinds = (ts: Token[]) => ts.filter((t) => t.kind).map((t) => `${t.kind}:${t.text}`);

describe('highlight', () => {
  it('keeps every character, in order', () => {
    const code = 'package main\n\nimport "fmt" // hi\n\nfunc main() {\n\tfmt.Println("a\\"b", nil, 42)\n}';
    expect(
      highlight(code, 'go')
        .map((t) => t.text)
        .join(''),
    ).toBe(code);
  });

  it('go', () => {
    expect(kinds(highlight('func main() { x := 42; fmt.Println("hi", nil) } // c', 'go'))).toEqual([
      'keyword:func',
      'call:main',
      'number:42',
      'call:Println',
      'string:"hi"',
      'literal:nil',
      'comment:// c',
    ]);
  });

  it('sh: commands, flags, assignments, comments only after whitespace, variables', () => {
    expect(kinds(highlight('make blog ARGS=-n  # preview\necho "$HOME" a#b ${X}', 'bash'))).toEqual([
      'call:make',
      'key:ARGS',
      'literal:-n',
      'comment:# preview',
      'call:echo',
      'string:"$HOME"',
      'var:${X}',
    ]);
  });

  it('sh: a command after |, &&, sudo, a keyword, $(; none after a continued line', () => {
    expect(
      kinds(
        highlight(
          '$ sudo apt install -y git | tee log && X=1 go test --race 2>&1\nif true; then ls $(pwd); fi\nrun \\\n  --flag arg',
          'sh',
        ),
      ),
    ).toEqual([
      'comment:$ ',
      'call:sudo',
      'call:apt',
      'literal:-y',
      'keyword:|',
      'call:tee',
      'keyword:&&',
      'key:X',
      'call:go',
      'literal:--race',
      'keyword:2>&1',
      'keyword:if',
      'call:true',
      'keyword:;',
      'keyword:then',
      'call:ls',
      'var:$(',
      'call:pwd',
      'keyword:)',
      'keyword:;',
      'keyword:fi',
      'call:run',
      'literal:--flag',
    ]);
  });

  it('yaml keys and literals', () => {
    expect(kinds(highlight('api:\n  - name: x # c\nflag: true', 'yml'))).toEqual([
      'key:api',
      'key:  - name',
      'comment:# c',
      'key:flag',
      'literal:true',
    ]);
  });

  it('json keys vs values', () => {
    expect(kinds(highlight('{"a": "b", "n": 1.5}', 'json'))).toEqual([
      'key:"a"',
      'string:"b"',
      'key:"n"',
      'number:1.5',
    ]);
  });

  it('unknown languages stay one plain token', () => {
    expect(highlight('<x>', 'cobol')).toEqual([{ text: '<x>' }]);
    expect(highlight('<x>', undefined)).toEqual([{ text: '<x>' }]);
  });

  it('language aliases', () => {
    expect(language('TypeScript')).toBe('js');
    expect(language('golang')).toBe('go');
    expect(language('nope')).toBeUndefined();
  });
});
