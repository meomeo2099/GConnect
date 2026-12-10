(() => {
  'use strict';

  const CFG = window.GCONNECT_ACCESS_CONFIG || {};
  const STORAGE_KEY = 'gconnectAccessUntil';
  let timer = null;
  let publisherButtonAdded = false;

  function sessionMinutes() {
    const n = Number(CFG.sessionMinutes || 60);
    return Number.isFinite(n) && n > 0 ? n : 60;
  }

  async function sha256(text) {
    const data = new TextEncoder().encode(text);
    const digest = await crypto.subtle.digest('SHA-256', data);
    return [...new Uint8Array(digest)].map(b => b.toString(16).padStart(2, '0')).join('');
  }

  function fmtLeft(ms) {
    const sec = Math.max(0, Math.ceil(ms / 1000));
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
  }

  function getUntil() {
    const n = Number(localStorage.getItem(STORAGE_KEY) || 0);
    return Number.isFinite(n) ? n : 0;
  }

  function setUntil(ts) {
    localStorage.setItem(STORAGE_KEY, String(ts));
  }

  function clearUntil() {
    localStorage.removeItem(STORAGE_KEY);
  }

  function escapeHtml(s='') {
    return String(s).replace(/[&<>"']/g, m => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#039;'}[m]));
  }

  function ensureUI() {
    if (document.getElementById('gconnectAccessGate')) return;

    const style = document.createElement('style');
    style.textContent = `
      #gconnectAccessGate{position:fixed;inset:0;z-index:99999;background:linear-gradient(135deg,#08111e 0%,#10243a 55%,#0c1726 100%);display:none;align-items:center;justify-content:center;padding:28px;font-family:Segoe UI,Arial,sans-serif;color:#e5edf7;overflow:auto}
      #gconnectAccessGate *{box-sizing:border-box}
      .gc-lock-wrap{width:min(980px,100%);display:grid;grid-template-columns:minmax(300px,1fr) minmax(320px,1fr);gap:20px;align-items:stretch}
      .gc-lock-card{background:rgba(255,255,255,.98);color:#172033;border:1px solid rgba(255,255,255,.12);border-radius:22px;padding:28px;box-shadow:0 24px 70px rgba(0,0,0,.35)}
      .gc-lock-brand{display:flex;align-items:center;gap:14px;margin-bottom:24px}
      .gc-lock-logo{width:52px;height:52px;border-radius:15px;background:#1677ff;display:grid;place-items:center;color:#fff;font-size:28px;font-weight:900;box-shadow:0 10px 28px rgba(22,119,255,.3)}
      .gc-lock-title{font-size:24px;font-weight:900;line-height:1.1}
      .gc-lock-sub{font-size:13px;color:#64748b;margin-top:5px}
      .gc-lock-input{width:100%;border:1px solid #cbd5e1;border-radius:12px;padding:13px 14px;font-size:16px;outline:none;margin-top:8px}
      .gc-lock-input:focus{border-color:#1677ff;box-shadow:0 0 0 3px rgba(22,119,255,.12)}
      .gc-lock-btn{width:100%;border:0;border-radius:12px;background:#1677ff;color:#fff;font-weight:800;padding:13px 16px;font-size:15px;cursor:pointer;margin-top:13px}
      .gc-lock-btn:hover{background:#0868dd}
      .gc-lock-error{min-height:21px;color:#dc2626;font-size:13px;margin-top:10px;font-weight:600}
      .gc-lock-note{font-size:12px;color:#64748b;line-height:1.6;margin-top:15px}
      .gc-donate-card{background:linear-gradient(145deg,#173376,#0754a5);border-radius:22px;padding:24px;color:#fff;box-shadow:0 24px 70px rgba(0,0,0,.35);display:flex;flex-direction:column;justify-content:center}
      .gc-donate-head{font-size:21px;font-weight:900;margin-bottom:8px}
      .gc-donate-text{font-size:13px;color:#dbeafe;line-height:1.6;margin-bottom:16px}
      .gc-donate-body{display:grid;grid-template-columns:190px 1fr;gap:18px;align-items:center}
      .gc-qr{width:190px;height:190px;object-fit:contain;background:#fff;border-radius:16px;padding:7px;box-shadow:0 10px 28px rgba(0,0,0,.24)}
      .gc-bank{font-size:21px;font-weight:900}.gc-label{font-size:12px;color:#bfdbfe;margin-top:11px}.gc-value{font-size:20px;font-weight:900;word-break:break-all}.gc-name{font-size:14px;font-weight:800;margin-top:3px}
      .gc-copy{border:1px solid rgba(255,255,255,.25);background:rgba(255,255,255,.12);color:#fff;border-radius:10px;padding:9px 12px;font-weight:700;cursor:pointer;margin-top:14px}
      #gconnectLockBadge{position:fixed;z-index:99990;right:18px;top:16px;background:#0f172a;color:#fff;border:1px solid rgba(255,255,255,.15);border-radius:999px;padding:8px 11px;display:none;align-items:center;gap:7px;font:600 12px/1 Segoe UI,Arial,sans-serif;box-shadow:0 8px 24px rgba(0,0,0,.25)}
      #gconnectLockBadge button{border:0;background:rgba(255,255,255,.12);color:#fff;border-radius:999px;padding:5px 8px;cursor:pointer;font-weight:700}
      #gconnectPublisherPasswordBtn{background:#166534!important}
      #gconnectPasswordMaker{position:fixed;inset:0;z-index:100000;background:rgba(2,6,23,.78);display:none;align-items:center;justify-content:center;padding:24px;font-family:Segoe UI,Arial,sans-serif}
      .gc-maker{width:min(480px,100%);background:#fff;border-radius:20px;padding:24px;color:#172033;box-shadow:0 24px 70px rgba(0,0,0,.4)}
      .gc-maker h3{margin:0 0 5px;font-size:21px}.gc-maker p{margin:0 0 16px;color:#64748b;font-size:13px;line-height:1.5}.gc-maker label{font-size:12px;color:#475569;font-weight:700}.gc-maker input,.gc-maker select{width:100%;border:1px solid #cbd5e1;border-radius:10px;padding:11px 12px;margin:6px 0 14px}.gc-maker-actions{display:flex;gap:9px}.gc-maker-actions button{flex:1;border:0;border-radius:10px;padding:11px;font-weight:800;cursor:pointer}.gc-primary{background:#1677ff;color:#fff}.gc-secondary{background:#e2e8f0;color:#334155}
      @media(max-width:780px){.gc-lock-wrap{grid-template-columns:1fr}.gc-donate-body{grid-template-columns:140px 1fr}.gc-qr{width:140px;height:140px}}
    `;
    document.head.appendChild(style);

    const gate = document.createElement('div');
    gate.id = 'gconnectAccessGate';
    gate.innerHTML = `
      <div class="gc-lock-wrap">
        <section class="gc-lock-card">
          <div class="gc-lock-brand">
            <div class="gc-lock-logo">G</div>
            <div><div class="gc-lock-title">GConnect</div><div class="gc-lock-sub">Nhập mật khẩu để tiếp tục</div></div>
          </div>
          <label style="font-size:13px;font-weight:800;color:#475569">Mật khẩu truy cập</label>
          <input id="gconnectAccessPassword" class="gc-lock-input" type="password" autocomplete="current-password" placeholder="Nhập mật khẩu..." />
          <button id="gconnectAccessSubmit" class="gc-lock-btn">🔓 Mở khóa GConnect</button>
          <div id="gconnectAccessError" class="gc-lock-error"></div>
          <div class="gc-lock-note">Sau khi mở khóa, GConnect sẽ tự khóa lại sau <b>${sessionMinutes()} phút</b>. Khi khóa lại, các thao tác trên giao diện sẽ bị chặn cho đến khi nhập lại mật khẩu.</div>
        </section>
        <section class="gc-donate-card">
          <div class="gc-donate-head">❤️ ỦNG HỘ TÁC GIẢ</div>
          <div class="gc-donate-text">Nếu GConnect hữu ích với bạn, bạn có thể ủng hộ tác giả bằng QR hoặc chuyển khoản bên dưới.</div>
          <div class="gc-donate-body">
            <img class="gc-qr" src="${escapeHtml(CFG.qrUrl || '')}" alt="QR ủng hộ" />
            <div>
              <div class="gc-bank">${escapeHtml(CFG.bankName || 'MBBank')}</div>
              <div class="gc-label">Số tài khoản</div>
              <div class="gc-value">${escapeHtml(CFG.accountNo || '')}</div>
              <div class="gc-label">Chủ tài khoản</div>
              <div class="gc-name">${escapeHtml(CFG.accountName || '')}</div>
              <button id="gconnectCopyAccount" class="gc-copy">📋 Sao chép STK</button>
            </div>
          </div>
        </section>
      </div>`;
    document.body.appendChild(gate);

    const badge = document.createElement('div');
    badge.id = 'gconnectLockBadge';
    badge.innerHTML = `<span>🔐 <span id="gconnectAccessCountdown">--:--</span></span><button id="gconnectLockNow">Khóa</button>`;
    document.body.appendChild(badge);

    const maker = document.createElement('div');
    maker.id = 'gconnectPasswordMaker';
    maker.innerHTML = `
      <div class="gc-maker">
        <h3>🔑 Tạo mật khẩu cho bản USER</h3>
        <p>Tạo file <b>access.json</b>, sau đó chép vào thư mục <b>config/access.json</b> của GConnect USER.</p>
        <label>Mật khẩu mới</label>
        <input id="gconnectNewAccessPassword" type="password" placeholder="Nhập mật khẩu mới" />
        <label>Thời gian tự khóa</label>
        <select id="gconnectNewSessionMinutes"><option value="15">15 phút</option><option value="30">30 phút</option><option value="60" selected>60 phút</option><option value="120">120 phút</option></select>
        <div id="gconnectMakerError" style="min-height:20px;color:#dc2626;font-size:12px;margin-bottom:8px"></div>
        <div class="gc-maker-actions"><button class="gc-secondary" id="gconnectMakerClose">Đóng</button><button class="gc-primary" id="gconnectMakerExport">⬇ Xuất access.json</button></div>
      </div>`;
    document.body.appendChild(maker);

    document.getElementById('gconnectAccessSubmit').addEventListener('click', unlock);
    document.getElementById('gconnectAccessPassword').addEventListener('keydown', e => { if (e.key === 'Enter') unlock(); });
    document.getElementById('gconnectLockNow').addEventListener('click', () => lockNow('Đã khóa GConnect.'));
    document.getElementById('gconnectCopyAccount').addEventListener('click', async () => {
      try { await navigator.clipboard.writeText(String(CFG.accountNo || '')); } catch (_) {}
      document.getElementById('gconnectCopyAccount').textContent = '✓ Đã sao chép';
      setTimeout(() => { const b=document.getElementById('gconnectCopyAccount'); if(b)b.textContent='📋 Sao chép STK'; }, 1300);
    });
    document.getElementById('gconnectMakerClose').addEventListener('click', () => { maker.style.display='none'; });
    document.getElementById('gconnectMakerExport').addEventListener('click', exportAccessConfig);
  }

  function showGate(message='') {
    ensureUI();
    clearInterval(timer);
    timer = null;
    const gate = document.getElementById('gconnectAccessGate');
    const badge = document.getElementById('gconnectLockBadge');
    const input = document.getElementById('gconnectAccessPassword');
    const err = document.getElementById('gconnectAccessError');
    gate.style.display = 'flex';
    badge.style.display = 'none';
    document.body.style.overflow = 'hidden';
    if (message) err.textContent = message;
    if (input) { input.value=''; setTimeout(()=>input.focus(), 80); }
  }

  function hideGate() {
    ensureUI();
    document.getElementById('gconnectAccessGate').style.display = 'none';
    document.getElementById('gconnectLockBadge').style.display = 'flex';
    document.body.style.overflow = '';
    startTimer();
    addPublisherToolIfNeeded();
  }

  async function unlock() {
    const input = document.getElementById('gconnectAccessPassword');
    const err = document.getElementById('gconnectAccessError');
    const password = input ? input.value : '';
    if (!password) { err.textContent='Hãy nhập mật khẩu.'; return; }
    err.textContent='Đang kiểm tra...';
    try {
      const hash = await sha256(password);
      if (!CFG.passwordHash || hash.toLowerCase() !== String(CFG.passwordHash).toLowerCase()) {
        err.textContent='Sai mật khẩu. Vui lòng thử lại.';
        if(input){input.select();}
        return;
      }
      const until = Date.now() + sessionMinutes() * 60 * 1000;
      setUntil(until);
      err.textContent='';
      hideGate();
    } catch (e) {
      err.textContent='Trình duyệt không hỗ trợ kiểm tra mật khẩu: '+e.message;
    }
  }

  function startTimer() {
    clearInterval(timer);
    const update = () => {
      const left = getUntil() - Date.now();
      const el = document.getElementById('gconnectAccessCountdown');
      if (left <= 0) {
        clearInterval(timer); timer=null; clearUntil(); showGate('Phiên truy cập đã hết hạn. Hãy nhập lại mật khẩu.');
        return;
      }
      if (el) el.textContent = fmtLeft(left);
    };
    update();
    timer = setInterval(update, 1000);
  }

  function lockNow(message='') {
    clearUntil();
    showGate(message);
  }

  async function addPublisherToolIfNeeded() {
    if (publisherButtonAdded) return;
    try {
      if (String(window.GCONNECT_EDITION || '').toLowerCase() !== 'publisher') {
        const r = await fetch('/api/health?_='+Date.now(), {cache:'no-store'});
        const d = await r.json();
        if ((d?.data?.edition || '').toLowerCase() !== 'publisher') return;
      }
      const badge = document.getElementById('gconnectLockBadge');
      const btn = document.createElement('button');
      btn.id = 'gconnectPublisherPasswordBtn';
      btn.textContent = '🔑 Tạo mật khẩu';
      btn.addEventListener('click', () => { document.getElementById('gconnectPasswordMaker').style.display='flex'; });
      badge.appendChild(btn);
      publisherButtonAdded = true;
    } catch (_) {}
  }

  async function exportAccessConfig() {
    const password = document.getElementById('gconnectNewAccessPassword').value;
    const minutes = Number(document.getElementById('gconnectNewSessionMinutes').value || 60);
    const err = document.getElementById('gconnectMakerError');
    if (password.length < 4) { err.textContent='Mật khẩu nên có ít nhất 4 ký tự.'; return; }
    err.textContent='';
    const passwordHash = await sha256(password);
    const obj = {
      passwordHash,
      sessionMinutes: minutes,
      bankName: CFG.bankName || 'MBBank',
      accountNo: CFG.accountNo || '',
      accountName: CFG.accountName || '',
      qrUrl: CFG.qrUrl || ''
    };
    const blob = new Blob([JSON.stringify(obj,null,2)+'\n'], {type:'application/json'});
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'access.json';
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(()=>URL.revokeObjectURL(a.href),1500);
    document.getElementById('gconnectPasswordMaker').style.display='none';
    document.getElementById('gconnectNewAccessPassword').value='';
  }

  // Bản PUBLISHER (chủ phát hành) không khóa màn hình: chỉ hiện nút tạo mật khẩu cho bản USER.
  function showPublisherTools() {
    ensureUI();
    const badge = document.getElementById('gconnectLockBadge');
    const countdown = document.getElementById('gconnectAccessCountdown');
    if (countdown && countdown.parentElement) countdown.parentElement.style.display = 'none';
    const lockBtn = document.getElementById('gconnectLockNow');
    if (lockBtn) lockBtn.style.display = 'none';
    badge.style.display = 'flex';
    addPublisherToolIfNeeded();
  }

  function init() {
    if (String(window.GCONNECT_EDITION || '').toLowerCase() === 'publisher') { showPublisherTools(); return; }
    ensureUI();
    const until = getUntil();
    if (until > Date.now()) hideGate();
    else { clearUntil(); showGate(); }
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
