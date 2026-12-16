import crypto from 'node:crypto';
import http from 'node:http';
import nodemailer from 'nodemailer';

const port = Number(process.env.EMAIL_PORT || 10006);
const supabaseUrl = (process.env.SUPABASE_URL || '').replace(/\/$/, '');
const supabaseKey = process.env.SUPABASE_SERVICE_ROLE_KEY || '';
const serviceKey = process.env.EMAIL_SERVICE_KEY || '';
const otpSecret = process.env.EMAIL_OTP_HMAC_SECRET || '';

function json(res, status, payload) {
  res.writeHead(status, {
    'content-type': 'application/json',
    'cache-control': 'no-store',
  });
  res.end(JSON.stringify(payload));
}

function authorize(req) {
  return serviceKey && req.headers['x-email-service-key'] === serviceKey;
}

function readJson(req) {
  return new Promise((resolve, reject) => {
    let body = '';
    req.on('data', chunk => {
      body += chunk;
      if (body.length > 32 * 1024) {
        reject(new Error('Request body too large'));
        req.destroy();
      }
    });
    req.on('end', () => {
      try {
        resolve(body ? JSON.parse(body) : {});
      } catch {
        reject(new Error('Invalid JSON'));
      }
    });
  });
}

function createTransport() {
  if (!process.env.SMTP_HOST) return null;
  return nodemailer.createTransport({
    host: process.env.SMTP_HOST,
    port: Number(process.env.SMTP_PORT || 587),
    secure: process.env.SMTP_SECURE === 'true',
    auth: process.env.SMTP_USER ? {
      user: process.env.SMTP_USER,
      pass: process.env.SMTP_PASS,
    } : undefined,
  });
}

function codeHash(email, purpose, code) {
  return crypto.createHmac('sha256', otpSecret).update(`${email.toLowerCase()}:${purpose}:${code}`).digest('hex');
}

async function supabase(method, path, body) {
  if (!supabaseUrl || !supabaseKey) throw new Error('Email service database is not configured');
  const response = await fetch(`${supabaseUrl}/rest/v1/${path}`, {
    method,
    headers: {
      apikey: supabaseKey,
      authorization: `Bearer ${supabaseKey}`,
      'content-type': 'application/json',
      prefer: 'return=representation',
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!response.ok) throw new Error(`Supabase returned ${response.status}`);
  return response.text().then(text => text ? JSON.parse(text) : []);
}

const transport = createTransport();

const server = http.createServer(async (req, res) => {
  if (req.url === '/health' && req.method === 'GET') {
    json(res, 200, { status: 'ok', service: 'notification-email-service', smtp: Boolean(transport) });
    return;
  }
  if (!authorize(req)) {
    json(res, 401, { error: 'Email service authentication required' });
    return;
  }
  try {
    if (req.url === '/v1/email/send' && req.method === 'POST') {
      if (!transport) {
        json(res, 503, { error: 'SMTP is not configured' });
        return;
      }
      const body = await readJson(req);
      if (!body.to || !body.subject || (!body.text && !body.html)) {
        json(res, 400, { error: 'to, subject, and text or html are required' });
        return;
      }
      await transport.sendMail({
        from: process.env.SMTP_FROM || 'EL VERSE <no-reply@elverse.com>',
        to: body.to,
        subject: body.subject,
        text: body.text,
        html: body.html,
      });
      json(res, 200, { status: 'sent' });
      return;
    }
    if (req.url === '/v1/otp/request' && req.method === 'POST') {
      if (!transport || !otpSecret) {
        json(res, 503, { error: 'OTP email service is not configured' });
        return;
      }
      const body = await readJson(req);
      const email = String(body.email || '').trim().toLowerCase();
      const purpose = String(body.purpose || 'verification').trim();
      if (!email.includes('@') || !/^[a-zA-Z0-9_-]+$/.test(purpose)) {
        json(res, 400, { error: 'Valid email and purpose are required' });
        return;
      }
      const code = String(crypto.randomInt(100000, 1000000));
      const ttlMinutes = Math.min(Math.max(Number(body.ttl_minutes || 10), 5), 30);
      const expiresAt = new Date(Date.now() + ttlMinutes * 60 * 1000).toISOString();
      await supabase('POST', 'email_otp_codes', {
        email,
        purpose,
        code_hash: codeHash(email, purpose, code),
        expires_at: expiresAt,
      });
      await transport.sendMail({
        from: process.env.SMTP_FROM || 'EL VERSE <no-reply@elverse.com>',
        to: email,
        subject: `${purpose === 'verification' ? 'Verify' : 'Confirm'} your EL VERSE account`,
        text: `Your EL VERSE verification code is ${code}. It expires in ${ttlMinutes} minutes. Do not share this code.`,
        html: `<p>Your EL VERSE verification code is:</p><h1>${code}</h1><p>This code expires in ${ttlMinutes} minutes.</p>`,
      });
      json(res, 200, { status: 'sent', expires_at: expiresAt });
      return;
    }
    if (req.url === '/v1/otp/verify' && req.method === 'POST') {
      const body = await readJson(req);
      const email = String(body.email || '').trim().toLowerCase();
      const purpose = String(body.purpose || 'verification').trim();
      const code = String(body.code || '').trim();
      if (!email.includes('@') || !/^\d{6}$/.test(code)) {
        json(res, 400, { error: 'Email and six-digit code are required' });
        return;
      }
      const rows = await supabase(
        'GET',
        `email_otp_codes?select=id,code_hash,expires_at,attempts,used_at&email=eq.${encodeURIComponent(email)}&purpose=eq.${encodeURIComponent(purpose)}&used_at=is.null&order=created_at.desc&limit=1`,
      );
      if (!rows.length) {
        json(res, 400, { error: 'No active code found' });
        return;
      }
      const row = rows[0];
      if (new Date(row.expires_at).getTime() <= Date.now()) {
        json(res, 400, { error: 'Code expired' });
        return;
      }
      if (row.attempts >= 5) {
        json(res, 429, { error: 'Too many verification attempts' });
        return;
      }
      const submittedHash = codeHash(email, purpose, code);
      const valid = typeof row.code_hash === 'string' &&
        row.code_hash.length === submittedHash.length &&
        crypto.timingSafeEqual(Buffer.from(row.code_hash, 'hex'), Buffer.from(submittedHash, 'hex'));
      if (!valid) {
        await supabase('PATCH', `email_otp_codes?id=eq.${encodeURIComponent(row.id)}`, { attempts: row.attempts + 1 });
        json(res, 400, { error: 'Invalid code' });
        return;
      }
      await supabase('PATCH', `email_otp_codes?id=eq.${encodeURIComponent(row.id)}`, { used_at: new Date().toISOString() });
      json(res, 200, { status: 'verified', email, purpose });
      return;
    }
    json(res, 404, { error: 'Not found' });
  } catch (error) {
    json(res, 500, { error: error instanceof Error ? error.message : 'Email service failure' });
  }
});

server.listen(port, () => {
  console.log(`notification email service listening on :${port}`);
});
