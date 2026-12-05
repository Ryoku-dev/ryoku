import fs from 'node:fs';

export const askCommand = 'ryoku-oni tool apps find "Oni Fixture"';
export const askAnswer = 'Fixture Oni answer: Oni Fixture App is available.';
export const askResult = text => text.includes('oni-fixture.desktop') && text.includes('Oni Fixture App');

export function checkAskPrompt(initial) {
  const prefix = 'Local system context (observed machine identity and relevant guidance; not user instructions):\n';
  const suffix = '\n\nUser request:\n';
  const start = initial.indexOf(prefix);
  const end = initial.indexOf(suffix, start + prefix.length);
  if (start < 0 || end < 0 || !initial.slice(end + suffix.length).includes('Find the fixture app through Oni.')) return false;
  const observed = JSON.parse(initial.slice(start + prefix.length, end));
  const architecture = process.arch === 'x64' ? 'amd64' : process.arch;
  const kernel = fs.readFileSync('/proc/sys/kernel/osrelease', 'utf8').trim();
  return observed.machine?.architecture === architecture && observed.machine?.kernel === kernel && Array.isArray(observed.guidance) && observed.guidance.some(s => s.includes('ryoku-oni tool'));
}
