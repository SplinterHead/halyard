import { AnsiUp } from 'ansi_up';

export interface FormattedLogLine {
  timestamp: string;
  content: string;
  htmlContent: string;
}

const ANSI_STRIP_REGEX =
  // eslint-disable-next-line no-control-regex
  /\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\([0-9A-Za-z]|\x1b/g;

const EMPTY_SUPERVISORD_LINE_REGEX =
  /^[A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2}\s+supervisord:\s+\S+\s*$/;

/**
 * Normalizes caret-escaped (`^[[0m`) or string-escaped (`\x1b[0m`, `\033[0m`,
 * `\u001b[0m`) terminal sequences into actual ESC (`\x1b`) characters so
 * `AnsiUp` can interpret and strip them cleanly.
 */
export function normalizeAnsiEscapes(input: string): string {
  return input
    .replace(/\^\[(?=\[[0-9;?]*[ -/]*[@-~]|\][0-9]*;|\([0-9A-Za-z])/g, '\x1b')
    .replace(/(?:\\x1b|\\033|\\u001b)(?=[\[\](])/gi, '\x1b');
}

/** Removes all ANSI escape sequences from a string, returning plain visible text. */
export function stripAnsi(input: string): string {
  return input.replace(ANSI_STRIP_REGEX, '');
}

/**
 * Creates a stateful log line formatter that tracks ANSI color/style state
 * across lines and suppresses lines that contain no printable log message.
 */
export function createLogFormatter() {
  let ansi = new AnsiUp();
  ansi.use_classes = true;

  const reset = () => {
    ansi = new AnsiUp();
    ansi.use_classes = true;
  };

  const processLine = (rawLine: string): FormattedLogLine | null => {
    const cleaned = rawLine.replace(/\r+$/, '');
    const tsMatch = cleaned.match(/^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z)\s*(.*)$/);
    const timestamp = tsMatch ? tsMatch[1] : '';
    const rawBody = tsMatch ? tsMatch[2] : cleaned;

    const normalized = normalizeAnsiEscapes(rawBody);
    // Feed AnsiUp before filtering so color/reset codes on empty lines still update state.
    const htmlContent = ansi.ansi_to_html(normalized);
    const visibleText = stripAnsi(normalized);

    if (visibleText.trim() === '' || EMPTY_SUPERVISORD_LINE_REGEX.test(visibleText)) {
      return null;
    }

    return {
      timestamp,
      content: visibleText,
      htmlContent,
    };
  };

  return {
    reset,
    processLine,
  };
}
