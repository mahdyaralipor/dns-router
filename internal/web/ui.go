package web

// indexHTML is the single-page control UI: set custom DNS, add/remove rules.
// No external assets — works fully offline on 127.0.0.1.
var indexHTML = []byte(`<!doctype html>
<html lang="fa" dir="rtl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>DNS Router</title>
<style>
  :root { --accent:#4f46e5; --bg:#0f172a; --card:#1e293b; --text:#e2e8f0; --muted:#94a3b8; --ok:#22c55e; --bad:#ef4444; }
  * { box-sizing:border-box; }
  body { font-family:system-ui,"Segoe UI",Tahoma,sans-serif; background:var(--bg); color:var(--text); margin:0; padding:2rem 1rem; }
  .wrap { max-width:640px; margin:0 auto; }
  h1 { font-size:1.4rem; display:flex; align-items:center; gap:.5rem; }
  .card { background:var(--card); border-radius:12px; padding:1.25rem; margin-bottom:1.25rem; }
  label { display:block; color:var(--muted); font-size:.85rem; margin-bottom:.4rem; }
  input, select { width:100%; padding:.6rem .7rem; border-radius:8px; border:1px solid #334155; background:#0f172a; color:var(--text); font-size:.95rem; }
  button { padding:.6rem 1rem; border-radius:8px; border:0; background:var(--accent); color:#fff; font-size:.9rem; cursor:pointer; }
  button:hover { filter:brightness(1.1); }
  button.ghost { background:transparent; border:1px solid #334155; color:var(--muted); }
  button.danger { background:var(--bad); }
  .row { display:flex; gap:.5rem; align-items:end; }
  .row > * { flex:1; }
  .row button { flex:0 0 auto; }
  ul { list-style:none; padding:0; margin:.75rem 0 0; }
  li { display:flex; align-items:center; justify-content:space-between; gap:.5rem; padding:.6rem .75rem; background:#0f172a; border-radius:8px; margin-bottom:.5rem; }
  .tag { font-size:.75rem; padding:.15rem .5rem; border-radius:99px; background:#312e81; color:#a5b4fc; }
  .tag.domain { background:#164e63; color:#67e8f9; }
  .muted { color:var(--muted); font-size:.8rem; }
  #status { font-size:.85rem; margin-top:.75rem; }
  .ok { color:var(--ok); } .bad { color:var(--bad); }
</style>
</head>
<body>
<div class="wrap">
  <h1>🧭 DNS Router</h1>

  <div class="card">
    <label>DNS سفارشی (فقط برای قواعد زیر — IP مثل 1.2.3.4 یا DoH مثل https://…/dns-query)</label>
    <div class="row">
      <input id="customdns" placeholder="مثلاً 9.9.9.9">
      <button onclick="saveDNS()">ذخیره</button>
    </div>
    <div class="muted" id="defaultdns"></div>
  </div>

  <div class="card">
    <label>قاعده جدید</label>
    <div class="row">
      <select id="rtype">
        <option value="app">اپلیکیشن (نام پروسه)</option>
        <option value="domain">سایت (دامنه)</option>
      </select>
      <input id="rvalue" placeholder="cursor یا chatgpt.com">
      <button onclick="addRule()">افزودن</button>
    </div>
  </div>

  <div class="card">
    <label>قواعد فعال</label>
    <ul id="rules"></ul>
    <div class="muted" id="empty">هنوز قاعده‌ای ثبت نشده.</div>
  </div>

  <div id="status"></div>
</div>
<script>
let cfg = { rules: [] };
async function api(path, opts) {
  const r = await fetch(path, opts);
  const j = await r.json();
  if (!r.ok) throw new Error(j.error || r.status);
  return j;
}
function say(msg, ok=true) {
  const el = document.getElementById('status');
  el.textContent = msg;
  el.className = ok ? 'ok' : 'bad';
  setTimeout(() => el.textContent = '', 3000);
}
async function load() {
  try {
    cfg = await api('/api/config');
    document.getElementById('customdns').value = cfg.custom_dns || '';
    const d = (cfg.default_upstreams || []).join(', ');
    document.getElementById('defaultdns').textContent =
      d ? 'پیش‌فرض سیستم (بدون قاعده): ' + d : '';
    render();
  } catch (e) { say('خطا در خواندن کانفیگ: ' + e.message, false); }
}
function render() {
  const ul = document.getElementById('rules');
  ul.innerHTML = '';
  const rules = cfg.rules || [];
  document.getElementById('empty').style.display = rules.length ? 'none' : 'block';
  rules.forEach((r, i) => {
    const li = document.createElement('li');
    const left = document.createElement('span');
    left.textContent = r.value;
    const right = document.createElement('span');
    right.style.display = 'flex'; right.style.gap = '.5rem'; right.style.alignItems = 'center';
    const tag = document.createElement('span');
    tag.className = 'tag ' + r.type;
    tag.textContent = r.type === 'app' ? 'اپ' : 'سایت';
    const del = document.createElement('button');
    del.className = 'ghost danger'; del.textContent = 'حذف';
    del.onclick = () => delRule(i);
    right.append(tag, del); li.append(left, right); ul.append(li);
  });
}
async function saveDNS() {
  try {
    cfg = await api('/api/config', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({ custom_dns: document.getElementById('customdns').value.trim() })
    });
    render(); say('DNS سفارشی ذخیره شد ✓');
  } catch (e) { say(e.message, false); }
}
async function addRule() {
  const value = document.getElementById('rvalue').value.trim();
  if (!value) return say('مقدار قاعده را وارد کنید', false);
  try {
    cfg = await api('/api/rules', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({ type: document.getElementById('rtype').value, value })
    });
    document.getElementById('rvalue').value = '';
    render(); say('قاعده افزوده شد ✓');
  } catch (e) { say(e.message, false); }
}
async function delRule(i) {
  try {
    cfg = await api('/api/rules/' + i, { method: 'DELETE' });
    render(); say('قاعده حذف شد ✓');
  } catch (e) { say(e.message, false); }
}
load();
</script>
</body>
</html>`)
