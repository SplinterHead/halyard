import test from 'node:test';
import assert from 'node:assert/strict';
import { createLogFormatter, normalizeAnsiEscapes, stripAnsi } from './ansi.ts';

test('normalizes caret and escaped ANSI sequences while leaving normal text alone', () => {
  assert.equal(normalizeAnsiEscapes('Loading...^[[0m'), 'Loading...\x1b[0m');
  assert.equal(normalizeAnsiEscapes('^[[1;32mOK^[[0m'), '\x1b[1;32mOK\x1b[0m');
  assert.equal(normalizeAnsiEscapes('array^[0] stays ^[not-ansi'), 'array^[0] stays ^[not-ansi');
  assert.equal(stripAnsi('\x1b[32mOK\x1b[0m'), 'OK');
});

test('suppresses lines that only contain colour codes or empty supervisord wrappers', () => {
  const fmt = createLogFormatter();

  assert.equal(fmt.processLine('2026-11-27T11:23:43.000Z ^[[0m'), null);
  assert.equal(fmt.processLine('2026-11-27T11:23:43.000Z \x1b[32m'), null);
  assert.equal(
    fmt.processLine('2026-11-27T11:23:43.000Z Nov 27 11:23:43 supervisord: valheim-updater ^[[0m'),
    null
  );
  assert.equal(
    fmt.processLine('2026-11-27T11:23:43.000Z Nov 27 11:23:43 supervisord: valheim-updater '),
    null
  );
});

test('preserves color state across lines and strips raw codes from output', () => {
  const fmt = createLogFormatter();

  // Line with only a green color code updates state without printing a blank line.
  assert.equal(fmt.processLine('2026-11-27T11:23:43.000Z ^[[32m'), null);

  const okLine = fmt.processLine('2026-11-27T11:23:43.000Z Nov 27 11:23:43 supervisord: valheim-updater OK');
  assert.ok(okLine);
  assert.equal(okLine.timestamp, '2026-11-27T11:23:43.000Z');
  assert.equal(okLine.content, 'Nov 27 11:23:43 supervisord: valheim-updater OK');
  assert.match(okLine.htmlContent, /class="ansi-green-fg"/);
  assert.doesNotMatch(okLine.htmlContent, /\^\[\[|\x1b/);

  // Reset line clears color without printing.
  assert.equal(fmt.processLine('2026-11-27T11:23:43.000Z ^[[0m'), null);

  const plainLine = fmt.processLine('2026-11-27T11:23:48.000Z Nov 27 11:23:48 supervisord: valheim-updater Waiting for user info...^[[0mOK ');
  assert.ok(plainLine);
  assert.doesNotMatch(plainLine.htmlContent, /ansi-green-fg|\^\[\[|\x1b/);
  assert.equal(plainLine.content, 'Nov 27 11:23:48 supervisord: valheim-updater Waiting for user info...OK ');
});

test('supports bright, bold, and inline colour transitions within a single line', () => {
  const fmt = createLogFormatter();
  const line = fmt.processLine('2026-11-27T11:23:46.123Z ^[[1;33mWARN^[[0m: ^[[92mReady^[[0m');
  assert.ok(line);
  assert.match(line.htmlContent, /font-weight:bold/);
  assert.match(line.htmlContent, /ansi-yellow-fg/);
  assert.match(line.htmlContent, /ansi-bright-green-fg/);
  assert.doesNotMatch(line.htmlContent, /\^\[\[|\x1b/);
});
