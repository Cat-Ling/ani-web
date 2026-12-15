// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

self.addEventListener('message', async (ev) => {
  const data = ev.data || {};
  const challenge = String(data.challenge || '');
  const difficulty = Math.max(8, Math.min(24, Number(data.difficulty) || 16));
  if (!challenge || !self.crypto || !self.crypto.subtle) {
    self.postMessage({ error: 'unsupported' });
    return;
  }

  const encoder = new TextEncoder();
  const maxIter = 10000000;
  const deadline = Date.now() + 20000;
  let nonce = 0;

  try {
    while (nonce < maxIter) {
      if ((nonce & 0x3ff) === 0 && Date.now() > deadline) {
        self.postMessage({ error: 'pow timeout' });
        return;
      }
      const candidate = nonce.toString(36);
      const digest = await self.crypto.subtle.digest('SHA-256', encoder.encode(`${challenge}:${candidate}`));
      const bytes = new Uint8Array(digest);
      if (hasLeadingZeroBits(bytes, difficulty)) {
        self.postMessage({ nonce: candidate });
        return;
      }
      nonce += 1;
    }
    self.postMessage({ error: 'pow limit exceeded' });
  } catch (err) {
    self.postMessage({ error: String((err && err.message) || err) });
  }
});

function hasLeadingZeroBits(bytes, target) {
  let zeroBits = 0;
  for (let i = 0; i < bytes.length; i++) {
    const b = bytes[i];
    if (b === 0) {
      zeroBits += 8;
      if (zeroBits >= target) return true;
    } else {
      zeroBits += Math.clz32(b) - 24;
      return zeroBits >= target;
    }
  }
  return zeroBits >= target;
}
