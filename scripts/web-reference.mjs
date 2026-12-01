// All visual comparisons use the deployed main snapshot, never a mutable dev checkout.
import {execFileSync} from 'node:child_process';
import {resolve} from 'node:path';

export const webReferenceCommit = 'acaddf56f8d8cea00ca96253a080f7d7258f2386';
export function webReference(project) {
  const root = resolve(process.env.NIGHTCORD_WEB_SOURCE || resolve(project, '.qa/web-main'));
  const git = (...args) => execFileSync('git', ['-C', root, ...args], {encoding:'utf8'}).trim();
  // origin/main can advance after fetch; the pinned, clean source is the baseline.
  const branch=git('rev-parse','--abbrev-ref','HEAD');
  if ((branch !== 'main' && branch !== 'HEAD') || git('rev-parse', 'HEAD') !== webReferenceCommit || git('status', '--porcelain')) {
    throw new Error(`Web reference must be clean main@${webReferenceCommit}: ${root}`);
  }
  return root;
}
export function browserOptions() {
  return {channel:process.env.NIGHTCORD_BROWSER_CHANNEL || undefined,
    executablePath:process.env.NIGHTCORD_TEST_CHROMIUM || undefined};
}
