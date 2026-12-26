/**
 * Proves one rendered test ran. `go test` exits 0 with "no tests to run"
 * when `-run` selects nothing, so a misspelled build tag or a renamed
 * test would pass the leg silently. This reads the `go test -json`
 * stream at argv[2], replays every event's output so the transcript
 * reads as `go test -v` would, and exits 1 unless one event passed the
 * top-level test argv[3] names: `Action` "pass" with `Test` exactly that
 * name, never a subtest.
 */
import { readFileSync } from 'node:fs';
import { fail, isMainModule } from '../gates/lib.ts';

/** The `go doc cmd/test2json` TestEvent fields this reader uses. */
interface TestEvent {
  Action?: string;
  Test?: string;
  Output?: string;
}

function main(): void {
  const [path, testName] = process.argv.slice(2);
  if (!path || !testName) fail('test-events: usage: node scripts/rendered/test-events.ts <go test -json output> <test name>');
  let matched: string | null = null;
  for (const line of readFileSync(path, 'utf8').split('\n')) {
    if (line.trim() === '') continue;
    let event: TestEvent;
    try {
      event = JSON.parse(line) as TestEvent;
    } catch {
      process.stdout.write(`${line}\n`);
      continue;
    }
    if (event.Output !== undefined) process.stdout.write(event.Output);
    if (event.Action === 'pass' && event.Test === testName) matched = line;
  }
  if (matched === null) {
    fail(`test-events: no "pass" event for ${testName} in the go test -json stream; it did not run or did not pass.`);
  }
  process.stdout.write(`test-events: matched ${matched}\n`);
}

if (isMainModule(import.meta.url)) {
  main();
}
