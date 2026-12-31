// Optional native browser check. Run with a verified Approver in an isolated
// loopback namespace. Only synthetic credentials and proposals are used.
const assert = require('node:assert/strict');
const { randomBytes, createHash } = require('node:crypto');
const fs = require('node:fs');
const { spawn } = require('node:child_process');
const { once } = require('node:events');
const os = require('node:os');
const path = require('node:path');
const { setTimeout: delay } = require('node:timers/promises');
const { chromium } = require('playwright');

const origin = 'http://127.0.0.1:9214';
const token = () => randomBytes(32).toString('hex');
const machine = token(), operator = token();

async function api(operation, data, status) {
  const response = await fetch(origin + '/v2/approvals/' + operation, {
    method: 'POST', redirect: 'error', signal: AbortSignal.timeout(5000),
    headers: { Authorization: 'Bearer ' + machine, 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
  assert.equal(response.status, status);
  return response.json();
}

async function check(browser) {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  page.setDefaultTimeout(5000);
  // Refresh just the expiry in the canonical single-step protocol vector.
  const vector = require(path.resolve('internal/approver/testdata/digests-v2.json')).vectors[0];
  const proposal = vector.proposal;
  proposal.valid_until = Math.floor(Date.now() / 1000) + 300;
  const bytes = Buffer.from(vector.canonical_hex, 'hex');
  bytes.writeBigUInt64BE(BigInt(proposal.valid_until), bytes.length - 8 - 4 - 36 * proposal.steps.length);
  proposal.request_digest = createHash('sha256').update(bytes).digest('hex');
  const opened = await api('open', proposal, 201);
  assert.equal(opened.approval_url, origin + '/approvals/' + opened.approval_id);
  await page.goto(opened.approval_url);
  await page.getByLabel('Operator credential').fill(operator);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.getByText(proposal.steps[0].command, { exact: false }).waitFor();
  await page.getByRole('button', { name: 'Approve once' }).click();
  await page.getByText('Approved · waiting for the gateway').waitFor();
  const grant = await api('lookup', { approval_id: opened.approval_id, caller: proposal.caller, step: 0 }, 200);
  assert.equal(grant.request_digest, proposal.request_digest);
  assert.equal(grant.step_digest, proposal.steps[0].step_digest);
  console.log('PASS: Chromium sign-in, review, native approval submission and matching Lookup');
}

async function main() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'approver-form-'));
  const file = name => path.join(dir, name);
  let server, browser;
  try {
    fs.writeFileSync(file('operator'), operator, { mode: 0o600 });
    fs.writeFileSync(file('machine'), machine, { mode: 0o600 });
    server = spawn(path.resolve(process.argv[2]), ['-origin', origin, '-db', file('ledger'),
      '-operator-file', file('operator'), '-token-file', file('machine')], { env: {}, stdio: 'ignore' });
    await once(server, 'spawn');
    let healthy = false;
    for (let attempt = 0; attempt < 50; attempt++) {
      const res = await fetch(origin + '/healthz', { redirect: 'error', signal: AbortSignal.timeout(500) }).catch(() => null);
      if (res?.ok) { healthy = true; break; }
      assert.equal(server.exitCode, null);
      await delay(100);
    }
    assert(healthy, 'Approver did not start');
    assert.equal(server.exitCode, null);
    browser = await chromium.launch({ executablePath: process.argv[3] });
    await check(browser);
    assert.equal(server.exitCode, null);
  } finally {
    try {
      if (browser) await browser.close();
    } finally {
      if (server?.kill('SIGTERM')) await once(server, 'exit');
      for (const name of fs.readdirSync(dir)) fs.unlinkSync(file(name));
      fs.rmdirSync(dir);
    }
  }
}
main().catch(error => { console.error('Browser smoke failed', error.name); process.exitCode = 1; });
